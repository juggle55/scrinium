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

const encode = (canvas: HTMLCanvasElement, type: string, how = quality) =>
  new Promise<Blob>((resolve, reject) => canvas.toBlob((blob) => (blob?.type === type ? resolve(blob) : reject(new Error("no image"))), type, how));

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
        return btoa(Array.from(new Uint8Array(await blob.arrayBuffer()), (byte) => String.fromCharCode(byte)).join(""));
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
