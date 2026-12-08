import json
import pathlib
import subprocess
import unittest


class ConfigurationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.root = pathlib.Path(__file__).resolve().parents[2]
        result = subprocess.run(
            ["docker", "compose", "--env-file", "deploy/db3/env.example",
             "-p", "onlyseans-db3", "-f", "docker-compose.yaml",
             "-f", "deploy/db3/compose.yaml", "config", "--format", "json"],
            cwd=cls.root, capture_output=True, text=True, encoding="utf-8",
            check=True,
        )
        cls.services = json.loads(result.stdout)["services"]

    def test_runtime_does_not_use_migration_role(self):
        for name in ("user", "persons", "catalog", "reviews"):
            self.assertEqual(self.services[name]["environment"]["PGUSER"],
                             "onlyseans_app", name)
        self.assertEqual(self.services["calendar-migrate"]["environment"]["PGUSER"],
                         "db3_owner")

    def test_ports_are_loopback_only(self):
        for name in ("db", "api-gateway", "rustfs", "prometheus", "grafana"):
            for port in self.services[name].get("ports", []):
                self.assertEqual(port["host_ip"], "127.0.0.1", name)

    def test_reviews_metrics_are_enabled(self):
        self.assertEqual(self.services["reviews"]["environment"]["METRICS_ADDR"],
                         ":9101")

    def test_configuration_is_connected_to_postgres(self):
        self.assertIn("config_file=/etc/postgresql/postgresql.conf",
                      self.services["db"]["command"])
        entry = (self.root / "deploy/db3/postgresql.conf").read_text()
        self.assertIn("include = '/etc/postgresql/conf.d/db3.conf'", entry)
        conf = (self.root / "deploy/db3/db3.conf").read_text()
        self.assertIn("hba_file = '/etc/postgresql/pg_hba.conf'", conf)


if __name__ == "__main__":
    unittest.main()
