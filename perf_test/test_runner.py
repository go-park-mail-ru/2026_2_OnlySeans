import unittest
import run


class SafetyTests(unittest.TestCase):
    def setUp(self):
        self.env = {"PERF_CONFIRM": "isolated-onlyseans"}

    def test_isolated_defaults(self):
        config = run.configuration(self.env)
        self.assertEqual(config["PGDATABASE"], "onlyseans_perf")
        self.assertEqual(config["FILM_COUNT"], "100000")
        self.assertEqual(config["API_BASE_URL"], "http://127.0.0.1:8080")

    def test_reject_production_and_remote(self):
        for edits in (
            {"PERF_CONFIRM": ""},
            {"API_BASE_URL": "https://onlyseans.ru"},
            {"API_BASE_URL": "http://localhost.example.com"},
            {"API_BASE_URL": "http://localhost:8080/api"},
            {"PGDATABASE": "onlyseans"},
            {"PGHOST": "remote"},
            {"PGHOSTADDR": "192.0.2.1"},
            {"PGSERVICE": "production"},
            {"FILM_COUNT": "100001"},
            {"READ_LIMIT": "101"},
        ):
            with self.subTest(edits=edits), self.assertRaises(ValueError):
                run.configuration(dict(self.env, **edits))

    def test_run_id(self):
        self.assertIsNotNone(run.RUN_RE.fullmatch("baseline-1"))
        for value in ("../prod", "bad id", "UPPER", "", "a" * 41):
            self.assertIsNone(run.RUN_RE.fullmatch(value))


if __name__ == "__main__":
    unittest.main()
