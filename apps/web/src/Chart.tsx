// Thin React wrapper around uPlot — canvas-based, handles tens of thousands of
// streaming points cheaply (research: uPlot for high-frequency time-series).
import { useEffect, useRef } from "react";
import uPlot from "uplot";
import "uplot/dist/uPlot.min.css";

export interface ChartProps {
  title: string;
  seriesLabels: string[]; // one per y-series (x is time, added internally)
  data: number[][]; // [xs, y1, y2, ...] aligned; xs in seconds
  height?: number;
  yLabel?: string;
}

const COLORS = ["#4f7cff", "#3fb950", "#d29922", "#f85149", "#a371f7"];

export function Chart({ title, seriesLabels, data, height = 220, yLabel }: ChartProps) {
  const ref = useRef<HTMLDivElement>(null);
  const plot = useRef<uPlot | null>(null);

  useEffect(() => {
    if (!ref.current) return;
    const opts: uPlot.Options = {
      title,
      width: ref.current.clientWidth || 700,
      height,
      scales: { x: { time: false } },
      axes: [
        { label: "elapsed (s)", stroke: "#9aa3b2", grid: { stroke: "#2a2f3a" }, ticks: { stroke: "#2a2f3a" } },
        { label: yLabel ?? "", stroke: "#9aa3b2", grid: { stroke: "#2a2f3a" }, ticks: { stroke: "#2a2f3a" } },
      ],
      series: [
        {},
        ...seriesLabels.map((label, i) => ({
          label,
          stroke: COLORS[i % COLORS.length],
          width: 1.5,
          points: { show: false },
        })),
      ],
      legend: { live: true },
    };
    plot.current = new uPlot(opts, data as uPlot.AlignedData, ref.current);
    const onResize = () => plot.current?.setSize({ width: ref.current!.clientWidth, height });
    window.addEventListener("resize", onResize);
    return () => {
      window.removeEventListener("resize", onResize);
      plot.current?.destroy();
      plot.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    plot.current?.setData(data as uPlot.AlignedData);
  }, [data]);

  return <div ref={ref} />;
}
