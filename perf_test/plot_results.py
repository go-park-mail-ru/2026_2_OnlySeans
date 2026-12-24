#!/usr/bin/env python3
from pathlib import Path
import json

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

RESULTS = Path(__file__).resolve().parent / "results" / "films-baseline-01"
PHASES = ("baseline", "indexes-restored", "optimized")
LABELS = ("Без вторичных индексов", "Индексы восстановлены", "Оптимизированный SQL")
COLORS = ("#8795a7", "#3f719c", "#238362")


def main():
    rps, p95 = [], []
    for phase in PHASES:
        metrics = json.loads((RESULTS / f"{phase}-offset-90000.json").read_text())["metrics"]
        rps.append(metrics["http_reqs{operation:read}"]["values"]["rate"])
        p95.append(metrics["http_req_duration{operation:read}"]["values"]["p(95)"] / 1000)
    fig, axes = plt.subplots(1, 2, figsize=(11.5, 3.9))
    fig.patch.set_facecolor("white")
    fig.suptitle("GET /films · limit=20, offset=90 000", x=0.02, y=0.96,
                 ha="left", fontsize=17, fontweight="bold", color="#18283b")
    for ax, values, title, labels, fmt in [
        (axes[0], rps, "Пропускная способность, RPS", LABELS, "{:.2f}"),
        (axes[1], p95, "Задержка p95, с", ("", "", ""), "{:.3f}"),
    ]:
        bars = ax.barh(range(3), values, height=0.5, color=COLORS)
        ax.set_yticks(range(3), labels)
        ax.invert_yaxis()
        ax.set_xlim(0, max(values) * 1.24)
        ax.set_title(title, fontsize=11.5, fontweight="bold", loc="left", pad=10)
        ax.bar_label(bars, labels=[fmt.format(value).replace(".", ",") for value in values],
                     padding=5, fontsize=10, color="#18283b", fontweight="bold")
        ax.spines[["top", "right", "left", "bottom"]].set_visible(False)
        ax.grid(axis="x", color="#e5e9ef", linewidth=0.8)
        ax.set_axisbelow(True)
        ax.tick_params(axis="both", length=0, labelsize=10, colors="#384c62")
    fig.subplots_adjust(left=0.25, right=0.975, top=0.78, bottom=0.18, wspace=0.24)
    fig.text(0.02, 0.035, "20 VU · 60 с на конфигурацию · 100 000 фильмов · 0% HTTP-ошибок",
             fontsize=10, color="#526579")
    fig.savefig(RESULTS / "comparison.png", dpi=160, facecolor="white")


if __name__ == "__main__":
    main()
