// Renders the PNG icons and the link preview image from their SVG sources.
// Run with `npm run images` after changing public/favicon.svg or
// images/og-image.svg, and commit the PNGs.
import { chromium } from "@playwright/test";
import { readFileSync } from "fs";
import { dirname, join } from "path";
import { fileURLToPath } from "url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const svg = (file) =>
  `data:image/svg+xml;base64,${readFileSync(join(root, file)).toString("base64")}`;

const outputs = [
  ["public/favicon.svg", "public/apple-touch-icon.png", 180, 180],
  ["public/favicon.svg", "public/icon-192.png", 192, 192],
  ["public/favicon.svg", "public/icon-512.png", 512, 512],
  ["images/og-image.svg", "public/og-image.png", 1200, 630],
];

const browser = await chromium.launch();
for (const [src, out, width, height] of outputs) {
  const page = await browser.newPage({ viewport: { width, height } });
  await page.setContent(
    `<body style="margin:0"><img src="${svg(src)}" width="${width}" height="${height}"></body>`,
  );
  await page.screenshot({ path: join(root, out), omitBackground: true });
  await page.close();
}
await browser.close();
