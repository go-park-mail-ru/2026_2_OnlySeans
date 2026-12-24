# Порядок оптимизации

После завершения базового тестирования `bash perf_test/next.sh` восстанавливает индексы, повторяет тесты с исходным SQL, меняет запрос списка фильмов, пересобирает catalog и запускает повторные тесты.

Изменение хранится в `optimization.patch`. В рабочей копии исходного commit его можно применить через:

```bash
git apply --check perf_test/optimization.patch
git apply perf_test/optimization.patch
```

На тестовом сервере патч уже применён. Результаты всех этапов приведены в [README.md](README.md).
