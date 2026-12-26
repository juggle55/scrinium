// Makes images ready for a message. This also removes what a camera has noted in them, such as
// the place where a photo was taken.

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

const encode = (canvas: HTMLCanvasElement, type: string) =>
  new Promise<Blob>((resolve, reject) => canvas.toBlob((blob) => (blob?.type === type ? resolve(blob) : reject(new Error("no image"))), type, quality));

function seesThrough(context: CanvasRenderingContext2D): boolean {
  const { data } = context.getImageData(0, 0, context.canvas.width, context.canvas.height);
  for (let i = 3; i < data.length; i += 4) {
    if (data[i] < 255) {
      return true;
    }
  }
  return false;
}
