const largestFile = 20 << 20
const largest = 140 << 10 // as in kit/theme/picture.go
const height = 160 // about four times what the bar shows, for fine screens and large text
const width = 960

/**
 * Reads a picture and draws it anew as a small PNG. So any photo will do, and nothing else that
 * the file holds, such as where it was taken, is kept. It throws if this is no picture.
 */
export async function toLogo(file: Blob): Promise<string> {
  if (file.size > largestFile) throw new Error('too large')
  const picture = await createImageBitmap(file)
  const canvas = document.createElement('canvas')
  for (let scale = Math.min(1, height / picture.height, width / picture.width); ; scale *= 0.7) {
    canvas.width = Math.max(1, Math.round(picture.width * scale))
    canvas.height = Math.max(1, Math.round(picture.height * scale))
    canvas.getContext('2d')!.drawImage(picture, 0, 0, canvas.width, canvas.height)
    const small = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/png'))
    if (!small) throw new Error('not drawn')
    if (small.size <= largest) return toBase64(new Uint8Array(await small.arrayBuffer()))
  }
}

function toBase64(bytes: Uint8Array) {
  let text = ''
  for (const b of bytes) text += String.fromCharCode(b)
  return btoa(text)
}

/** The page rules allow no pictures from anywhere but the server, so a new logo is drawn. */
export async function draw(logo: string, canvas: HTMLCanvasElement) {
  const picture = await createImageBitmap(new Blob([Uint8Array.from(atob(logo), (c) => c.charCodeAt(0))]))
  canvas.width = picture.width
  canvas.height = picture.height
  canvas.getContext('2d')!.drawImage(picture, 0, 0)
}
