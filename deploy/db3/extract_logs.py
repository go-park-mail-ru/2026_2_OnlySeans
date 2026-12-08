import argparse
import csv
import pathlib

parser = argparse.ArgumentParser(description="Extract full PostgreSQL CSV messages, including multiline query plans.")
parser.add_argument("--output-dir", type=pathlib.Path, default=pathlib.Path("/evidence"))
parser.add_argument("logs", nargs="+")
args = parser.parse_args()
args.output_dir.mkdir(parents=True, exist_ok=True)

outputs = {"slow-queries": [], "auto-explain": [], "sql-errors": []}
for name in args.logs:
    with open(name, encoding="utf-8", newline="") as stream:
        for row in csv.reader(stream):
            if len(row) < 14:
                continue
            message = row[13]
            if "plan:" in message:
                outputs["auto-explain"].append(message)
            if "duration:" in message:
                outputs["slow-queries"].append(message)
            if row[11] in {"ERROR", "FATAL", "PANIC"}:
                outputs["sql-errors"].append(message)
for key, messages in outputs.items():
    if not messages:
        raise SystemExit("Missing real log evidence: " + key)
    (args.output_dir / (key + ".txt")).write_text(
        "\n\n".join(messages) + "\n", encoding="utf-8"
    )
