#!/bin/sh
set -eu

api=${FILM_LOCATIONS_API:-http://127.0.0.1:8080}
api=${api%/}
credentials=${FILM_LOCATIONS_ADMIN_CREDENTIALS:-}
if [ ! -r "$credentials" ]; then
    printf '%s\n' 'Укажите FILM_LOCATIONS_ADMIN_CREDENTIALS — путь к JSON с email и password тестового админа.' >&2
    exit 1
fi

umask 077
test_dir=$(mktemp -d)
cookies="$test_dir/cookies"
response="$test_dir/response.json"
location_path=

cleanup() {
    if [ -n "$location_path" ]; then
        if ! curl -fsS --max-time 10 -b "$cookies" -X DELETE "$api$location_path" >/dev/null; then
            printf 'Не удалось убрать тестовую локацию %s\n' "$location_path" >&2
        fi
    fi
    rm -f "$cookies" "$response"
    rmdir "$test_dir"
}
trap cleanup 0
trap 'exit 130' INT
trap 'exit 143' TERM

request() {
    expected=$1 method=$2 path=$3
    shift 3

    status=$(curl -sS --max-time 15 -o "$response" -w '%{http_code}' \
        -X "$method" "$api$path" "$@")
    printf '%s %s → HTTP %s\n' "$method" "$path" "$status"
    if [ "$status" != "$expected" ]; then
        printf 'Ожидался HTTP %s. Ответ сервера:\n' "$expected" >&2
        cat "$response" >&2
        exit 1
    fi
}

assert_json() {
    assertion_message=$1
    shift

    if ! jq -e "$@" "$response" >/dev/null; then
        printf 'Проверка не прошла: %s\n' "$assertion_message" >&2
        exit 1
    fi
    printf '  %s\n' "$assertion_message"
}

check_map_location() {
    expected_presence=$1
    map_limit=50
    map_offset=0
    while :; do
        request 200 GET "/film-locations?limit=$map_limit&offset=$map_offset"
        assert_json 'Ответ карты содержит locations и has_more' --argjson limit "$map_limit" \
            '(.has_more | type) == "boolean" and (.locations | type) == "array"
            and (.locations | length) <= $limit
            and (if .has_more then (.locations | length) == $limit else true end)'

        if jq -e --argjson id "$location_id" 'any(.locations[]; .id == $id)' "$response" >/dev/null; then
            if [ "$expected_presence" = absent ]; then
                printf 'Удалённая локация %s осталась на общей карте.\n' "$location_id" >&2
                exit 1
            fi
            return
        fi

        if ! jq -e '.has_more' "$response" >/dev/null; then
            if [ "$expected_presence" = absent ]; then
                return
            fi
            printf 'Локация %s не найдена на общей карте.\n' "$location_id" >&2
            exit 1
        fi
        map_offset=$((map_offset + map_limit))
    done
}

printf '\n%s\n' 'Подготовка тестовой точки администратором'
request 200 POST /login -c "$cookies" -H 'Content-Type: application/json' --data-binary "@$credentials"
request 200 GET '/films?limit=1'
if ! film_id=$(jq -er '.films[0].id | select(type == "number" and . > 0 and . == floor)' "$response"); then
    printf '%s\n' 'Для проверки в локальной базе нужен хотя бы один фильм.' >&2
    exit 1
fi
film_locations="/films/$film_id/locations"
initial_description='Описание для проверки карт'
updated_description='Описание обновлено через curl'
create_payload=$(jq -cn --arg description "$initial_description" '
    {
        name: "Временная точка для проверки API",
        kind: "filming",
        description: $description,
        coordinates: {latitude: 55.7558, longitude: 37.6176}
    }
')
request 201 POST "$film_locations" -b "$cookies" -c "$cookies" \
    -H 'Content-Type: application/json' --data-binary "$create_payload"
location_id=$(jq -er '.id | select(type == "number" and . > 0 and . == floor)' "$response")
location_path="$film_locations/$location_id"
assert_json 'Точка сохранена у выбранного фильма с координатами' --argjson film "$film_id" \
    '.film_id == $film and .coordinates == {latitude: 55.7558, longitude: 37.6176}'

printf '\n%s\n' 'Сценарий зрителя: общая карта → точка → фильм → локации фильма'
check_map_location present
assert_json 'Созданная точка сразу доступна на общей карте' \
    --argjson id "$location_id" --arg description "$initial_description" \
    'any(.locations[]; .id == $id and .description == $description)'
selected_film=$(jq -er --argjson id "$location_id" \
    '.locations[] | select(.id == $id) | .film_id' "$response")
[ "$selected_film" = "$film_id" ]
request 200 GET "/films/$selected_film"
assert_json 'По film_id из точки открывается карточка фильма' --argjson id "$selected_film" \
    '.film.id == $id and (.film.title | length) > 0'
request 200 GET "/films/$selected_film/locations"
assert_json 'Список содержит точку с карты и локации только этого фильма' \
    --argjson id "$location_id" --argjson film "$selected_film" \
    'any(.locations[]; .id == $id) and all(.locations[]; .film_id == $film)'

printf '\n%s\n' 'Негативные проверки'
request 400 GET '/film-locations?limit=0'
assert_json 'Нулевой limit отклонён' '.error == "invalid limit"'
request 400 GET '/film-locations?offset=-1'
assert_json 'Отрицательный offset отклонён' '.error == "invalid offset"'
update_payload=$(jq -cn --arg description "$updated_description" '{description: $description}')
request 401 PATCH "$location_path" -H 'Content-Type: application/json' --data-binary "$update_payload"
assert_json 'Гость не может редактировать точку' '.error == "unauthorized"'
request 400 PATCH "$location_path" -b "$cookies" -c "$cookies" \
    -H 'Content-Type: application/json' \
    --data-binary '{"clear_coordinates":true,"coordinates":{"latitude":55.7558,"longitude":37.6176}}'
assert_json 'Нельзя одновременно задать и очистить координаты' '.error == "invalid film location"'

printf '\n%s\n' 'Сценарий администратора: редактирование → проверка на карте → удаление'
request 200 PATCH "$location_path" -b "$cookies" -c "$cookies" \
    -H 'Content-Type: application/json' --data-binary "$update_payload"
assert_json 'PATCH вернул обновлённое описание' --argjson id "$location_id" \
    --arg description "$updated_description" '.id == $id and .description == $description'
request 200 GET "$film_locations"
assert_json 'Новое описание видно в списке фильма' --argjson id "$location_id" \
    --arg description "$updated_description" 'any(.locations[]; .id == $id and .description == $description)'
check_map_location present
assert_json 'Новое описание видно на общей карте' --argjson id "$location_id" \
    --arg description "$updated_description" 'any(.locations[]; .id == $id and .description == $description)'

request 204 DELETE "$location_path" -b "$cookies" -c "$cookies"
deleted_location_path=$location_path
location_path=
if [ -s "$response" ]; then
    printf '%s\n' 'После удаления ожидалось пустое тело ответа.' >&2
    exit 1
fi
request 200 GET "$film_locations"
assert_json 'Удалённой точки нет в списке фильма' --argjson id "$location_id" \
    'any(.locations[]; .id == $id) | not'
check_map_location absent
printf '%s\n' '  Удалённой точки нет на общей карте.'
request 404 PATCH "$deleted_location_path" -b "$cookies" -c "$cookies" \
    -H 'Content-Type: application/json' --data-binary "$update_payload"
assert_json 'Удалённую локацию нельзя отредактировать' '.error == "film location not found"'

printf '\n%s\n' 'Все проверки API локаций прошли.'
