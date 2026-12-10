/** The longest side an image is uploaded with. */
export const MAX_IMAGE_SIDE = 2048;

/** The quality a photograph is saved with when it is scaled down. */
const QUALITY = 0.86;

const shown = ['image/jpeg', 'image/png', 'image/webp', 'image/gif'];

/**
 * Makes an image ready to go up: one with a side longer than MAX_IMAGE_SIDE is
 * scaled down to it, and one in a format a browser cannot show as it is (HEIC
 * from an iPhone, among others) turns into JPEG. That saves space on the
 * server and turns what only some browsers read into what all of them do.
 *
 * A file that is not an image, is small enough already, or cannot be read
 * here goes up unchanged.
 */
export async function prepareImage(file: File): Promise<File> {
  if (!file.type.startsWith('image/') || file.type === 'image/svg+xml') return file;
  // Without a canvas nothing can be redrawn; a test environment stops here.
  const canvas = document.createElement('canvas');
  const context = canvas.getContext('2d');
  if (!context) return file;

  let image: HTMLImageElement;
  try {
    image = await show(file);
  } catch {
    // A format this browser does not read goes up as it is.
    return file;
  }
  const side = Math.max(image.naturalWidth, image.naturalHeight);
  // Small enough and in a format every browser shows: nothing to do.
  if (side <= MAX_IMAGE_SIDE && shown.includes(file.type)) return file;

  const scale = Math.min(1, MAX_IMAGE_SIDE / side);
  canvas.width = Math.round(image.naturalWidth * scale);
  canvas.height = Math.round(image.naturalHeight * scale);
  context.drawImage(image, 0, 0, canvas.width, canvas.height);
  // A picture with transparent places keeps them; everything else is a photograph.
  const type = file.type === 'image/png' ? 'image/png' : 'image/jpeg';
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, type, QUALITY));
  // A file that did not get smaller is the better copy already.
  if (!blob || (type === file.type && blob.size >= file.size)) return file;
  const base = file.name.replace(/\.[^.]*$/, '');
  return new File([blob], `${base}.${type === 'image/png' ? 'png' : 'jpg'}`, { type, lastModified: file.lastModified });
}

/** Reads an image the way a browser shows it, with the orientation of the camera applied. */
function show(file: File): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const image = new Image();
    image.onload = () => {
      URL.revokeObjectURL(url);
      resolve(image);
    };
    image.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error(`cannot read ${file.name}`));
    };
    image.src = url;
  });
}
