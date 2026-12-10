import { afterEach, describe, expect, it, vi } from 'vitest';

import { MAX_IMAGE_SIDE, prepareImage } from './image';

function photo(name: string, type: string, content = 'the file'): File {
  return new File([content], name, { type, lastModified: 1_700_000_000_000 });
}

/**
 * Stands in for a browser that reads every image at the size given and saves
 * whatever is drawn as a file of the size asked for. The one canvas it has is
 * returned, with what was drawn on it.
 */
function fakeBrowser(width: number, height: number, savedType: string, savedSize: number) {
  const canvas = document.createElement('canvas');
  const drawImage = vi.fn();
  vi.stubGlobal('Image', class {
    onload: (() => void) | null = null;
    naturalWidth = width;
    naturalHeight = height;
    set src(_value: string) {
      setTimeout(() => this.onload?.(), 0);
    }
  });
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:photo', revokeObjectURL: () => {} }));
  const createElement = document.createElement.bind(document);
  vi.spyOn(document, 'createElement').mockImplementation((tag: string, options?: ElementCreationOptions) =>
    tag === 'canvas' ? canvas : createElement(tag, options),
  );
  vi.spyOn(canvas, 'getContext').mockReturnValue({ drawImage } as unknown as CanvasRenderingContext2D);
  vi.spyOn(canvas, 'toBlob').mockImplementation((callback) => {
    callback(new Blob(['x'.repeat(savedSize)], { type: savedType }));
  });
  return { canvas, drawImage };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('an image on its way up', () => {
  it('is left alone when it is not an image, or is a drawing of vectors', async () => {
    await expect(prepareImage(photo('notes.txt', 'text/plain'))).resolves.toMatchObject({ name: 'notes.txt' });
    await expect(prepareImage(photo('logo.svg', 'image/svg+xml'))).resolves.toMatchObject({ name: 'logo.svg' });
  });

  it('is left alone where nothing can be drawn, as in this test environment', async () => {
    const file = photo('big.jpg', 'image/jpeg');
    await expect(prepareImage(file)).resolves.toBe(file);
  });

  it('stays as it is when it is small enough and every browser shows it', async () => {
    const { canvas, drawImage } = fakeBrowser(1200, 900, 'image/jpeg', 100);
    const file = photo('small.jpg', 'image/jpeg', 'x'.repeat(200));
    await expect(prepareImage(file)).resolves.toBe(file);
    expect(drawImage).not.toHaveBeenCalled();
    // The canvas was left at the size a new one has.
    expect([canvas.width, canvas.height]).toEqual([300, 150]);
  });

  it('turns into JPEG when only some browsers read it', async () => {
    fakeBrowser(4032, 3024, 'image/jpeg', 500);
    const file = photo('IMG_4032.heic', 'image/heic', 'x'.repeat(900));
    await expect(prepareImage(file)).resolves.toMatchObject({ name: 'IMG_4032.jpg', type: 'image/jpeg', size: 500, lastModified: file.lastModified });
  });

  it('is scaled down to the longest side allowed, keeping its shape', async () => {
    const { canvas, drawImage } = fakeBrowser(4096, 3072, 'image/jpeg', 300);
    const ready = await prepareImage(photo('photo.jpg', 'image/jpeg', 'x'.repeat(800)));
    expect(drawImage).toHaveBeenCalledTimes(1);
    expect([canvas.width, canvas.height]).toEqual([MAX_IMAGE_SIDE, 1536]);
    expect(ready).toMatchObject({ name: 'photo.jpg', type: 'image/jpeg', size: 300 });
  });

  it('is scaled by its long side when it stands upright', async () => {
    const { canvas } = fakeBrowser(900, 4096, 'image/jpeg', 200);
    await prepareImage(photo('strip.jpg', 'image/jpeg'));
    expect([canvas.width, canvas.height]).toEqual([450, MAX_IMAGE_SIDE]);
  });

  it('keeps its transparency as PNG, and its name', async () => {
    fakeBrowser(3000, 3000, 'image/png', 700);
    const ready = await prepareImage(photo('scheme.png', 'image/png', 'x'.repeat(2000)));
    expect(ready).toMatchObject({ name: 'scheme.png', type: 'image/png', size: 700 });
  });

  it('stays as it is when scaling did not make it smaller', async () => {
    fakeBrowser(4096, 3072, 'image/jpeg', 900);
    const file = photo('photo.jpg', 'image/jpeg', 'x'.repeat(800));
    await expect(prepareImage(file)).resolves.toBe(file);
  });

  it('goes up as it is when the browser cannot read it', async () => {
    vi.stubGlobal('Image', class {
      onerror: (() => void) | null = null;
      set src(_value: string) {
        setTimeout(() => this.onerror?.(), 0);
      }
    });
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:photo', revokeObjectURL: () => {} }));
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage: vi.fn() } as unknown as CanvasRenderingContext2D);
    const file = photo('odd.heif', 'image/heif');
    await expect(prepareImage(file)).resolves.toBe(file);
  });
});
