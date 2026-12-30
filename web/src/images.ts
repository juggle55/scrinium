// Makes images ready for a message. This also removes what a camera has noted in them, such as
// the place where a photo was taken.

import { fitOf } from "./pictureFit.ts";

/** The longer side, in pixels. */
const maxSide = 1600;
const quality = 0.85;
/** A photo as PNG is many times larger than as JPEG. A drawing is not. */
const muchLarger = 2;

/** What can be put into a text. The server checks the data again. */
export const isPicture = (type: string) => /^image\/(png|jpeg|gif|webp)$/.test(type);

/** Throws if the browser cannot show the file. */
export async function shrink(file: File): Promise<Blob> {
  if (!isPicture(file.type)) {
    throw new Error("no image");
  }
  const picture = await createImageBitmap(file, { imageOrientation: "from-image" }); // the right way round
  try {
    if (file.type === "image/gif") {
      return file; // it may move
    }
    const scale = Math.min(1, maxSide / Math.max(picture.width, picture.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.round(picture.width * scale));
    canvas.height = Math.max(1, Math.round(picture.height * scale));
    const context = canvas.getContext("2d", { willReadFrequently: true })!;
    context.imageSmoothingQuality = "high";
    context.drawImage(picture, 0, 0, canvas.width, canvas.height);
    if (file.type === "image/jpeg") {
      return await encode(canvas, "image/jpeg");
    }
    const png = await encode(canvas, "image/png");
    if (seesThrough(context)) {
      return png;
    }
    const jpeg = await encode(canvas, "image/jpeg");
    return png.size > muchLarger * jpeg.size ? jpeg : png;
  } finally {
    picture.close();
  }
}

const encode = (canvas: HTMLCanvasElement, type: string, how = quality) =>
  new Promise<Blob>((resolve, reject) => canvas.toBlob((blob) => (blob?.type === type ? resolve(blob) : reject(new Error("no image"))), type, how));

const base64 = async (blob: Blob) => btoa(Array.from(new Uint8Array(await blob.arrayBuffer()), (byte) => String.fromCharCode(byte)).join(""));

/** Of a photo of a contact, in pixels and in bytes: each change sends it with everything else. */
const portraitSide = 512;
const portraitSize = 100_000;

/** Cuts the middle out of a picture, for a contact. The result is a JPEG in base64. */
export async function portrait(file: File): Promise<string> {
  if (!isPicture(file.type)) {
    throw new Error("no image");
  }
  const picture = await createImageBitmap(file, { imageOrientation: "from-image" });
  try {
    const cut = Math.min(picture.width, picture.height);
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = Math.min(portraitSide, cut);
    const context = canvas.getContext("2d")!;
    context.fillStyle = "white"; // behind what can be seen through, which a JPEG cannot have
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.imageSmoothingQuality = "high";
    context.drawImage(picture, (picture.width - cut) / 2, (picture.height - cut) / 2, cut, cut, 0, 0, canvas.width, canvas.height);
    for (const how of [quality, 0.7, 0.5, 0.3, 0.1]) {
      const blob = await encode(canvas, "image/jpeg", how);
      if (blob.size < portraitSize) {
        return base64(blob);
      }
    }
    throw new Error("too large");
  } finally {
    picture.close();
  }
}

function seesThrough(context: CanvasRenderingContext2D): boolean {
  const { data } = context.getImageData(0, 0, context.canvas.width, context.canvas.height);
  for (let i = 3; i < data.length; i += 4) {
    if (data[i] < 255) {
      return true;
    }
  }
  return false;
}

/** Of a picture for an account, in pixels: what the server takes. */
const buttonSide = 160;
/** Large enough to find what is drawn, and to make it smaller well. */
const lookSide = 480;
/** Nobody has a logo larger than that, and reading it would take long. */
const maxFile = 10_000_000;
export const isSVG = (file: File) => file.type === "image/svg+xml" || /\.svg$/i.test(file.name);
/** What can be chosen for an account. */
export const accountPictures = "image/svg+xml,.svg,image/png,image/jpeg,image/webp,image/gif";

/**
 * Makes the picture of an account of a file, as PNG in base64. Nothing of the file itself is kept: an SVG could have scripts.
 * In an image, browsers run none of them, and load nothing that it names. Throws if the browser cannot show it.
 */
export async function accountPicture(file: File): Promise<string> {
  if (file.size > maxFile || !(isSVG(file) || isPicture(file.type))) {
    throw new Error("no image");
  }
  const picture = isSVG(file) ? await drawingOf(await file.text()) : await createImageBitmap(file, { imageOrientation: "from-image" });
  const share = lookSide / Math.max(picture.width, picture.height);
  const [width, height] = [picture.width, picture.height].map((n) => Math.max(1, Math.round(n * share)));
  const look = canvasOf(width, height);
  look.drawImage(picture, 0, 0, width, height);
  const fit = fitOf(look.getImageData(0, 0, width, height).data, width, height);
  if (!fit) {
    throw new Error("nothing to see");
  }
  const context = canvasOf(buttonSide, buttonSide);
  if (fit.ground) {
    context.fillStyle = fit.ground;
    context.fillRect(0, 0, buttonSide, buttonSide);
  }
  const scale = buttonSide / 2 / fit.radius;
  context.drawImage(picture, buttonSide / 2 - fit.x * scale, buttonSide / 2 - fit.y * scale, width * scale, height * scale);
  return base64(await encode(context.canvas, "image/png"));
}

/** The same for a drawing of our own, which is a square already. */
export async function ownDrawing(svg: string): Promise<string> {
  const context = canvasOf(buttonSide, buttonSide);
  context.drawImage(await drawingOf(svg), 0, 0, buttonSide, buttonSide);
  return base64(await encode(context.canvas, "image/png"));
}

function canvasOf(width: number, height: number): CanvasRenderingContext2D {
  const canvas = document.createElement("canvas");
  [canvas.width, canvas.height] = [width, height];
  const context = canvas.getContext("2d", { willReadFrequently: true })!;
  context.imageSmoothingQuality = "high";
  return context;
}

/** An SVG as an image. It gets a size, because without one, not every browser can draw it. */
async function drawingOf(text: string): Promise<HTMLImageElement> {
  const root = new DOMParser().parseFromString(text, "image/svg+xml").documentElement;
  if (root.localName !== "svg" || root.querySelector("parsererror")) {
    throw new Error("no image");
  }
  // Scripts would not run anyway. With HTML in it, which some programs add for themselves, browsers do not let us read the picture.
  root.querySelectorAll("script, foreignObject").forEach((part) => part.remove());
  const own = ["width", "height"].map((name) => (/^\s*[\d.]+(px)?\s*$/.test(root.getAttribute(name) ?? "") ? parseFloat(root.getAttribute(name)!) : 0));
  const box = (root.getAttribute("viewBox") ?? "").trim().split(/[\s,]+/).map(Number);
  const hasBox = box.length === 4 && box[2] > 0 && box[3] > 0;
  const [width, height] = hasBox ? [box[2], box[3]] : own;
  if (!(width > 0 && height > 0)) {
    throw new Error("no size");
  }
  if (!hasBox) {
    root.setAttribute("viewBox", `0 0 ${width} ${height}`);
  }
  const share = lookSide / Math.max(width, height);
  root.setAttribute("width", String(width * share));
  root.setAttribute("height", String(height * share));
  const address = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(root)], { type: "image/svg+xml" }));
  try {
    const image = new Image();
    image.src = address;
    await image.decode();
    return image;
  } finally {
    URL.revokeObjectURL(address);
  }
}
