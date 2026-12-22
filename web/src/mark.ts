// The built-in marks, drawn as pieces that fly in from outside and settle into place (mark.css):
//   - the rose, Rosélune's own: five rose petals, a blush bloom inside them, the moon at its heart
//   - the umbrella: a canopy seen from above, eight panels alternating red and white
//   - confetti, in the Postmodernism look's colours: a canary sun with a black rim, a cobalt crescent
//     moon cradling it, a mint zigzag, a pink triangle and a cobalt dot
//   - the pixel rose: the rose on a grid of 16 by 16, in square pixels; the Minecraft look shows it in
//     place of the rose
//   - the drawbridge: DrawBridge's own mark (bridgemark.tsx) with its leaves down - an arch over the water,
//     two towers, the leaves on their cables meeting in a seam of light
//   - the farewell letter: an envelope in Prussian blue sealed with crimson wax, a heart pressed in the
//     seal; the Farewell Letter look shows it in place of the rose, and it moves its own way (mark.css):
//     the flap closes, the seal is stamped, the heart beats, and the letter is sent
//   - the lantern: an old lantern with snow on its cap and a heart for a flame; the Silent Night look
//     shows it in place of the rose, and it moves its own way too (mark.css): it comes down swinging, the
//     snow settles, the flame catches and beats, and its light opens the page
// dx/dy point away from the centre - where a piece comes from; i orders them (the animation delay).
// internal/panel/brandmarks.go draws the same pieces for the loading screens and subscription pages.

export interface Wedge {
  d: string
  fill: string
  white: boolean // a light piece on the edge: a faint outline keeps it on light pages
  dx: number
  dy: number
  i: number
}

export type BuiltinMark = 'rose' | 'umbrella' | 'confetti' | 'pixel' | 'bridge' | 'letter' | 'lantern'

const ROSE = '#c13a66'
const BLUSH = '#fbe1e9'
const HEART = '#9e2a50'
const PXLIGHT = '#e76a93'
export const RED = '#d8232a'
export const WHITE = '#f5f3ef'
const D = 0.7071
const LT_BODY = '#1d4a8f'
const LT_SIDE = '#2c62ad'
const LT_LOW = '#3b76c2'
const LT_FLAP = '#143a77'
const LT_WAX = '#b0263f'
const LT_HEART = '#f6d3da'
const LN_RING = '#5b83c9'
const LN_FRAME = '#6d95da'
const LN_GLASS = '#14306c'
const LN_LIGHT = '#ffb04f2e'
const LN_FLAME = '#ffb04f'
const LN_CORE = '#fff1cc'
const LN_CAP = '#2a55a4'
const LN_SNOW = '#f3f8ff'
const EDGE = '#17151a'
const SUN = '#ffd23f'
const COBALT = '#2346d8'
const PINK = '#ff9dc2'
const MINT = '#6fdcb9'
const STEEL = '#8193ad'
const STEELSOFT = '#8193ad8c'
const STEELFAINT = '#8193ad59'
const BRGLOW = '#8fb8ff'

export const MARKS: Record<BuiltinMark, Wedge[]> = {
  rose: [
    { d: 'M12 12C9.41 10.24 6.92 6.32 8.62 3.38C9.74 2.15 11.44 2.18 12 2.9C12.56 2.18 14.26 2.15 15.38 3.38C17.08 6.32 14.59 10.24 12 12Z', fill: ROSE, white: false, dx: 0, dy: -1, i: 0 },
    { d: 'M12 12C12.88 9 15.84 5.42 19.16 6.12C20.67 6.81 21.17 8.43 20.65 9.19C21.51 9.5 22.07 11.1 21.25 12.55C18.97 15.07 14.48 13.91 12 12Z', fill: ROSE, white: false, dx: 0.9511, dy: -0.309, i: 1 },
    { d: 'M12 12C15.13 11.91 19.45 13.61 19.81 16.99C19.61 18.64 18.23 19.61 17.35 19.36C17.32 20.28 15.96 21.29 14.33 20.97C11.23 19.58 10.95 14.95 12 12Z', fill: ROSE, white: false, dx: 0.5878, dy: 0.809, i: 2 },
    { d: 'M12 12C13.05 14.95 12.77 19.58 9.67 20.97C8.04 21.29 6.68 20.28 6.65 19.36C5.77 19.61 4.39 18.64 4.19 16.99C4.55 13.61 8.87 11.91 12 12Z', fill: ROSE, white: false, dx: -0.5878, dy: 0.809, i: 3 },
    { d: 'M12 12C9.52 13.91 5.03 15.07 2.75 12.55C1.93 11.1 2.49 9.5 3.35 9.19C2.83 8.43 3.33 6.81 4.84 6.12C8.16 5.42 11.12 9 12 12Z', fill: ROSE, white: false, dx: -0.9511, dy: -0.309, i: 4 },
    { d: 'M12 12C11.32 10.13 11.49 7.19 13.46 6.32C14.51 6.1 15.36 6.76 15.38 7.35C15.95 7.18 16.84 7.79 16.95 8.86C16.73 11 13.99 12.07 12 12Z', fill: BLUSH, white: false, dx: 0.5878, dy: -0.809, i: 2.5 },
    { d: 'M12 12C13.57 10.78 16.42 10.03 17.86 11.63C18.39 12.56 18.03 13.58 17.47 13.78C17.8 14.26 17.5 15.3 16.52 15.74C14.42 16.19 12.55 13.91 12 12Z', fill: BLUSH, white: false, dx: 0.9511, dy: 0.309, i: 3.5 },
    { d: 'M12 12C13.65 13.12 15.24 15.6 14.16 17.46C13.44 18.25 12.36 18.22 12 17.75C11.64 18.22 10.56 18.25 9.84 17.46C8.76 15.6 10.35 13.12 12 12Z', fill: BLUSH, white: false, dx: 0, dy: 1, i: 4.5 },
    { d: 'M12 12C11.45 13.91 9.58 16.19 7.48 15.74C6.5 15.3 6.2 14.26 6.53 13.78C5.97 13.58 5.61 12.56 6.14 11.63C7.58 10.03 10.43 10.78 12 12Z', fill: BLUSH, white: false, dx: -0.9511, dy: 0.309, i: 5.5 },
    { d: 'M12 12C10.01 12.07 7.27 11 7.05 8.86C7.16 7.79 8.05 7.18 8.62 7.35C8.64 6.76 9.49 6.1 10.54 6.32C12.51 7.19 12.68 10.13 12 12Z', fill: BLUSH, white: false, dx: -0.5878, dy: -0.809, i: 6.5 },
    { d: 'M12.2 9.71A2.3 2.3 0 1 0 14.09 12.97A1.89 1.89 0 1 1 12.2 9.71Z', fill: HEART, white: false, dx: 0, dy: 0, i: 7.5 },
  ],
  umbrella: [
    { d: 'M12 12L16.02 2.3L7.98 2.3Z', fill: RED, white: false, dx: 0, dy: -1, i: 0 },
    { d: 'M12 12L21.7 7.98L16.02 2.3Z', fill: WHITE, white: true, dx: D, dy: -D, i: 1 },
    { d: 'M12 12L21.7 16.02L21.7 7.98Z', fill: RED, white: false, dx: 1, dy: 0, i: 2 },
    { d: 'M12 12L16.02 21.7L21.7 16.02Z', fill: WHITE, white: true, dx: D, dy: D, i: 3 },
    { d: 'M12 12L7.98 21.7L16.02 21.7Z', fill: RED, white: false, dx: 0, dy: 1, i: 4 },
    { d: 'M12 12L2.3 16.02L7.98 21.7Z', fill: WHITE, white: true, dx: -D, dy: D, i: 5 },
    { d: 'M12 12L2.3 7.98L2.3 16.02Z', fill: RED, white: false, dx: -1, dy: 0, i: 6 },
    { d: 'M12 12L7.98 2.3L2.3 7.98Z', fill: WHITE, white: true, dx: -D, dy: -D, i: 7 },
  ],
  confetti: [
    { d: 'M9 8.4A6.6 6.6 0 1 1 22.2 8.4A6.6 6.6 0 1 1 9 8.4Z', fill: EDGE, white: false, dx: D, dy: -D, i: 0 },
    { d: 'M10 8.4A5.6 5.6 0 1 1 21.2 8.4A5.6 5.6 0 1 1 10 8.4Z', fill: SUN, white: false, dx: D, dy: -D, i: 0.6 },
    { d: 'M1.8 4.55L3.5 1.85L5.2 4.55L6.9 1.85L8.6 4.55L8.6 6.25L6.9 3.55L5.2 6.25L3.5 3.55L1.8 6.25Z', fill: MINT, white: true, dx: -D, dy: -D, i: 1.4 },
    { d: 'M14.4 22.3L22.3 22.3L22.3 14.4Z', fill: PINK, white: true, dx: D, dy: D, i: 2.2 },
    { d: 'M7.01 6.87A7.9 7.9 0 1 0 16.82 17.12A7.1 7.1 0 0 1 7.01 6.87Z', fill: COBALT, white: false, dx: -1, dy: 0, i: 3 },
    { d: 'M9.05 2.1A1.25 1.25 0 1 1 11.55 2.1A1.25 1.25 0 1 1 9.05 2.1Z', fill: COBALT, white: false, dx: 0, dy: -1, i: 3.8 },
  ],
  pixel: [
    { d: 'M9 0h6v1.5h-6zM3 1.5h6v1.5h-6zM15 1.5h6v1.5h-6z', fill: HEART, white: false, dx: 0, dy: -1, i: 0 },
    { d: 'M9 1.5h6v1.5h-6zM3 3h7.5v1.5h-7.5zM13.5 3h7.5v1.5h-7.5zM6 4.5h12v1.5h-12zM6 6h3v1.5h-3zM15 6h3v1.5h-3z', fill: ROSE, white: false, dx: 0, dy: -1, i: 0 },
    { d: 'M10.5 3h3v1.5h-3zM4.5 4.5h1.5v1.5h-1.5zM18 4.5h1.5v1.5h-1.5z', fill: PXLIGHT, white: false, dx: 0, dy: -1, i: 0 },
    { d: 'M21 3h1.5v1.5h-1.5zM21 4.5h1.5v1.5h-1.5zM21 6h1.5v1.5h-1.5zM19.5 7.5h1.5v1.5h-1.5zM21 9h1.5v1.5h-1.5zM22.5 10.5h1.5v1.5h-1.5zM22.5 12h1.5v1.5h-1.5zM21 13.5h1.5v1.5h-1.5zM19.5 15h1.5v1.5h-1.5zM21 16.5h1.5v1.5h-1.5zM21 18h1.5v1.5h-1.5zM21 19.5h1.5v1.5h-1.5z', fill: HEART, white: false, dx: 1, dy: 0, i: 1 },
    { d: 'M19.5 4.5h1.5v1.5h-1.5zM18 6h3v1.5h-3zM16.5 7.5h3v1.5h-3zM18 9h3v1.5h-3zM18 10.5h4.5v1.5h-4.5zM18 12h1.5v1.5h-1.5zM21 12h1.5v1.5h-1.5zM18 13.5h3v1.5h-3zM16.5 15h3v1.5h-3zM18 16.5h3v1.5h-3zM19.5 18h1.5v1.5h-1.5z', fill: ROSE, white: false, dx: 1, dy: 0, i: 1 },
    { d: 'M19.5 12h1.5v1.5h-1.5z', fill: PXLIGHT, white: false, dx: 1, dy: 0, i: 1 },
    { d: 'M6 16.5h3v1.5h-3zM15 16.5h3v1.5h-3zM6 18h12v1.5h-12zM3 19.5h6v1.5h-6zM10.5 19.5h3v1.5h-3zM15 19.5h6v1.5h-6zM9 21h1.5v1.5h-1.5zM13.5 21h1.5v1.5h-1.5z', fill: ROSE, white: false, dx: 0, dy: 1, i: 2 },
    { d: 'M4.5 18h1.5v1.5h-1.5zM18 18h1.5v1.5h-1.5zM10.5 21h3v1.5h-3z', fill: PXLIGHT, white: false, dx: 0, dy: 1, i: 2 },
    { d: 'M9 19.5h1.5v1.5h-1.5zM13.5 19.5h1.5v1.5h-1.5zM3 21h6v1.5h-6zM15 21h6v1.5h-6zM9 22.5h6v1.5h-6z', fill: HEART, white: false, dx: 0, dy: 1, i: 2 },
    { d: 'M1.5 3h1.5v1.5h-1.5zM1.5 4.5h1.5v1.5h-1.5zM1.5 6h1.5v1.5h-1.5zM3 7.5h1.5v1.5h-1.5zM1.5 9h1.5v1.5h-1.5zM0 10.5h1.5v1.5h-1.5zM0 12h1.5v1.5h-1.5zM1.5 13.5h1.5v1.5h-1.5zM3 15h1.5v1.5h-1.5zM1.5 16.5h1.5v1.5h-1.5zM1.5 18h1.5v1.5h-1.5zM1.5 19.5h1.5v1.5h-1.5z', fill: HEART, white: false, dx: -1, dy: 0, i: 3 },
    { d: 'M3 4.5h1.5v1.5h-1.5zM3 6h3v1.5h-3zM4.5 7.5h3v1.5h-3zM3 9h3v1.5h-3zM1.5 10.5h4.5v1.5h-4.5zM1.5 12h1.5v1.5h-1.5zM4.5 12h1.5v1.5h-1.5zM3 13.5h3v1.5h-3zM4.5 15h3v1.5h-3zM3 16.5h3v1.5h-3zM3 18h1.5v1.5h-1.5z', fill: ROSE, white: false, dx: -1, dy: 0, i: 3 },
    { d: 'M3 12h1.5v1.5h-1.5z', fill: PXLIGHT, white: false, dx: -1, dy: 0, i: 3 },
    { d: 'M9 6h6v1.5h-6zM7.5 7.5h3v1.5h-3zM13.5 7.5h3v1.5h-3zM6 9h3v1.5h-3zM12 9h6v1.5h-6zM6 10.5h3v1.5h-3zM12 10.5h6v1.5h-6zM6 12h3v1.5h-3zM12 12h6v1.5h-6zM6 13.5h4.5v1.5h-4.5zM13.5 13.5h4.5v1.5h-4.5zM7.5 15h4.5v1.5h-4.5zM15 15h1.5v1.5h-1.5zM9 16.5h6v1.5h-6z', fill: BLUSH, white: true, dx: 0, dy: 0, i: 5 },
    { d: 'M10.5 7.5h3v1.5h-3zM9 9h3v1.5h-3zM9 10.5h3v1.5h-3zM9 12h3v1.5h-3zM10.5 13.5h3v1.5h-3zM12 15h3v1.5h-3z', fill: HEART, white: false, dx: 0, dy: 0, i: 6 },
  ],
  bridge: [
    { d: 'M1.8 16.33A10.2 10.2 0 0 1 22.2 16.33L21.92 16.33A9.92 9.92 0 0 0 2.08 16.33Z', fill: STEEL, white: false, dx: 0, dy: -1, i: 0 },
    { d: 'M3.04 16.33A8.96 8.96 0 0 1 20.96 16.33L20.83 16.33A8.83 8.83 0 0 0 3.17 16.33Z', fill: STEELFAINT, white: false, dx: 0, dy: -1, i: 0.4 },
    { d: 'M11.92 6.27L11.92 9.31L12.08 9.31L12.08 6.27Z', fill: STEELSOFT, white: false, dx: 0, dy: -1, i: 0.8 },
    { d: 'M3.93 16.33L4.1 10.95L4.63 10.13L5.15 10.95L5.33 16.33ZM4.51 14.34L6.38 14.34L6.38 15.04L4.51 15.04ZM5.89 14.69A0.49 0.49 0 1 1 6.87 14.69A0.49 0.49 0 1 1 5.89 14.69ZM6.08 14.69A0.3 0.3 0 1 0 6.69 14.69A0.3 0.3 0 1 0 6.08 14.69Z', fill: STEEL, white: false, dx: -1, dy: 0, i: 1.2 },
    { d: 'M18.67 16.33L18.85 10.95L19.37 10.13L19.9 10.95L20.07 16.33ZM17.62 14.34L19.49 14.34L19.49 15.04L17.62 15.04ZM17.13 14.69A0.49 0.49 0 1 1 18.11 14.69A0.49 0.49 0 1 1 17.13 14.69ZM17.31 14.69A0.3 0.3 0 1 0 17.92 14.69A0.3 0.3 0 1 0 17.31 14.69Z', fill: STEEL, white: false, dx: 1, dy: 0, i: 1.5 },
    { d: 'M4.6 10.52L8.71 13.77L8.77 13.69L4.66 10.44ZM4.6 10.52L10.4 13.82L10.45 13.74L4.65 10.44ZM4.61 10.52L11.87 13.86L11.91 13.78L4.65 10.44Z', fill: STEELSOFT, white: false, dx: -0.7071, dy: -0.7071, i: 2.1 },
    { d: 'M19.34 10.44L15.23 13.69L15.29 13.77L19.4 10.52ZM19.35 10.44L13.55 13.74L13.6 13.82L19.4 10.52ZM19.35 10.44L12.09 13.78L12.13 13.86L19.39 10.52Z', fill: STEELSOFT, white: false, dx: 0.7071, dy: -0.7071, i: 2.4 },
    { d: 'M6.03 14.15L12 14.41L12 14.97L6.03 15.23Z', fill: STEEL, white: false, dx: -0.7071, dy: 0.7071, i: 2.9 },
    { d: 'M17.97 14.15L12 14.41L12 14.97L17.97 15.23Z', fill: STEEL, white: false, dx: 0.7071, dy: 0.7071, i: 3.2 },
    { d: 'M6.61 13.58L11.76 13.81L11.77 13.7L6.62 13.46ZM7.14 14.22L7.14 13.59L7.03 13.59L7.03 14.22ZM8.19 14.26L8.19 13.63L8.09 13.63L8.09 14.26ZM9.24 14.29L9.24 13.66L9.14 13.66L9.14 14.29ZM10.3 14.33L10.3 13.7L10.19 13.7L10.19 14.33ZM11.35 14.36L11.35 13.73L11.25 13.73L11.25 14.36Z', fill: STEELSOFT, white: false, dx: -0.7071, dy: 0.7071, i: 3.5 },
    { d: 'M17.38 13.46L12.23 13.7L12.24 13.81L17.39 13.58ZM16.97 14.22L16.97 13.59L16.86 13.59L16.86 14.22ZM15.91 14.26L15.91 13.63L15.81 13.63L15.81 14.26ZM14.86 14.29L14.86 13.66L14.76 13.66L14.76 14.29ZM13.81 14.33L13.81 13.7L13.7 13.7L13.7 14.33ZM12.75 14.36L12.75 13.73L12.65 13.73L12.65 14.36Z', fill: STEELSOFT, white: false, dx: 0.7071, dy: 0.7071, i: 3.8 },
    { d: 'M10.95 14.69A1.05 0.42 0 1 1 13.05 14.69A1.05 0.42 0 1 1 10.95 14.69Z', fill: BRGLOW, white: false, dx: 0, dy: 0, i: 4.4 },
    { d: 'M1 16.41L23 16.41L23 16.25L1 16.25Z', fill: STEELSOFT, white: false, dx: 0, dy: 1, i: 4.8 },
    { d: 'M4.28 17.08L4.98 17.08L4.98 16.98L4.28 16.98ZM5.56 17.08L6.27 17.08L6.27 16.98L5.56 16.98ZM6.85 17.08L7.55 17.08L7.55 16.98L6.85 16.98ZM8.14 17.08L8.84 17.08L8.84 16.98L8.14 16.98ZM9.43 17.08L10.13 17.08L10.13 16.98L9.43 16.98ZM13.64 17.08L14.34 17.08L14.34 16.98L13.64 16.98ZM14.93 17.08L15.63 17.08L15.63 16.98L14.93 16.98ZM16.21 17.08L16.91 17.08L16.91 16.98L16.21 16.98ZM17.5 17.08L18.2 17.08L18.2 16.98L17.5 16.98ZM18.79 17.08L19.49 17.08L19.49 16.98L18.79 16.98ZM8.02 17.79L8.72 17.79L8.72 17.68L8.02 17.68ZM9.31 17.79L10.01 17.79L10.01 17.68L9.31 17.68ZM10.6 17.79L11.3 17.79L11.3 17.68L10.6 17.68ZM11.88 17.79L12.59 17.79L12.59 17.68L11.88 17.68ZM13.17 17.79L13.87 17.79L13.87 17.68L13.17 17.68ZM14.46 17.79L15.16 17.79L15.16 17.68L14.46 17.68ZM15.74 17.79L15.98 17.79L15.98 17.68L15.74 17.68Z', fill: STEELFAINT, white: false, dx: 0, dy: 1, i: 5.2 },
  ],
  letter: [
    { d: 'M3.7 6H20.3A1.2 1.2 0 0 1 21.5 7.2V17.3A1.2 1.2 0 0 1 20.3 18.5H3.7A1.2 1.2 0 0 1 2.5 17.3V7.2A1.2 1.2 0 0 1 3.7 6Z', fill: LT_BODY, white: false, dx: 0, dy: 1, i: 0 },
    { d: 'M2.5 7.6L10.3 13.3L2.5 18.1Z', fill: LT_SIDE, white: false, dx: -1, dy: 0, i: 1 },
    { d: 'M21.5 7.6L13.7 13.3L21.5 18.1Z', fill: LT_SIDE, white: false, dx: 1, dy: 0, i: 1.6 },
    { d: 'M3.4 18.5L12 12.1L20.6 18.5Z', fill: LT_LOW, white: false, dx: 0, dy: 1, i: 2.2 },
    { d: 'M3 6.2L12 13.4L21 6.2Z', fill: LT_FLAP, white: false, dx: 0, dy: -1, i: 3.2 },
    { d: 'M15.22 13.4L15.26 13.97L14.91 14.46L14.45 14.81L14.16 15.21L13.94 15.71L13.56 16.1L13.01 16.18L12.48 16.11L12 16.19L11.47 16.43L10.88 16.49L10.4 16.16L10.11 15.65L9.8 15.25L9.36 14.92L9.01 14.49L8.99 13.93L9.22 13.4L9.35 12.93L9.27 12.41L9.25 11.81L9.56 11.35L10.08 11.12L10.56 10.91L10.96 10.55L11.44 10.2L12 10.19L12.51 10.52L12.93 10.85L13.4 10.97L13.97 11.06L14.4 11.39L14.56 11.92L14.64 12.44L14.9 12.89Z', fill: LT_WAX, white: false, dx: 0, dy: 0, i: 4.4 },
    { d: 'M12 15.2C10.5 14.2 9.9 13.4 9.9 12.6A1.07 1.07 0 0 1 12 12.4A1.07 1.07 0 0 1 14.1 12.6C14.1 13.4 13.5 14.2 12 15.2Z', fill: LT_HEART, white: false, dx: 0, dy: 0, i: 5.2 },
  ],
  lantern: [
    { d: 'M8.1 6.6V5.5A3.9 3.9 0 0 1 15.9 5.5V6.6H15V5.5A3 3 0 0 0 9 5.5V6.6Z', fill: LN_RING, white: false, dx: 0, dy: -1, i: 0 },
    { d: 'M6.4 9.4H17.6C19.4 11.9 19.6 15.9 17.8 19H6.2C4.4 15.9 4.6 11.9 6.4 9.4Z', fill: LN_FRAME, white: false, dx: 0, dy: 1, i: 0.5 },
    { d: 'M7.4 9.4H16.6C18.2 12 18.3 15.8 16.8 19H7.2C5.7 15.8 5.8 12 7.4 9.4Z', fill: LN_GLASS, white: false, dx: 0, dy: 0, i: 1 },
    { d: 'M12 10.2A4.2 4.2 0 0 1 12 18.6A4.2 4.2 0 0 1 12 10.2Z', fill: LN_LIGHT, white: false, dx: 0, dy: 0, i: 3 },
    { d: 'M12 18.1C9.3 16.3 8.3 15 8.3 13.4A1.95 1.95 0 0 1 12 12.4A1.95 1.95 0 0 1 15.7 13.4C15.7 15 14.7 16.3 12 18.1Z', fill: LN_FLAME, white: false, dx: 0, dy: 0, i: 4 },
    { d: 'M12 17C10.6 16 10.1 15.3 10.1 14.5A1 1 0 0 1 12 14A1 1 0 0 1 13.9 14.5C13.9 15.3 13.4 16 12 17Z', fill: LN_CORE, white: false, dx: 0, dy: 0, i: 4.5 },
    { d: 'M6.6 18.7H17.4L18.5 20.7A.6 .6 0 0 1 18 21.6H6A.6 .6 0 0 1 5.5 20.7Z', fill: LN_CAP, white: false, dx: 0, dy: 1, i: 0.8 },
    { d: 'M6 8.7C6.5 6.6 8.8 5.6 12 5.6C15.2 5.6 17.5 6.6 18 8.7A.55 .55 0 0 1 17.9 9.8H6.1A.55 .55 0 0 1 6 8.7Z', fill: LN_CAP, white: false, dx: 0, dy: -1, i: 1.4 },
    { d: 'M6.7 8C7.3 6.1 9.3 5 12 5C14.7 5 16.7 6.1 17.3 8C17.5 8.8 16.5 9.1 16.1 8.4C15.8 7.8 15 7.8 14.7 8.4C14.4 9.2 13.3 9.2 13 8.4C12.7 7.7 11.7 7.6 11.4 8.2C11 8.9 9.9 8.9 9.7 8.2C9.4 7.6 8.4 7.6 8 8.3C7.6 9 6.5 8.8 6.7 8Z', fill: LN_SNOW, white: true, dx: 0, dy: -1, i: 2.4 },
  ],
}

// markPieces are the pieces of a built-in mark: the chosen one, or another for a preview.
export const builtinMark = (m?: string | null): BuiltinMark =>
  m === 'umbrella' || m === 'confetti' || m === 'pixel' || m === 'bridge' || m === 'letter' || m === 'lantern' ? m : 'rose'
// markShown is the mark drawn for a choice: the rose stands aside in three looks - the look of blocks has
// no curves, so its rose is the pixel one; the Farewell Letter look sends its letter instead, and
// Silent Night hangs out its lantern
export const markShown = (mark?: string): BuiltinMark => {
  const m = builtinMark(mark || brand.mark)
  if (m !== 'rose') return m
  const look = document.documentElement.dataset.theme
  return look === 'minecraft' ? 'pixel' : look === 'farewell' ? 'letter' : look === 'silentnight' ? 'lantern' : m
}
export const markPieces = (mark?: string): Wedge[] => MARKS[markShown(mark)]

export type MarkMode = 'still' | 'once' | 'loop'

// The logo the operator chose (Settings › Panel › Logo): a built-in mark (the rose, the umbrella, confetti, the pixel rose, the drawbridge, the farewell letter or the lantern) or
// an uploaded image, and how it moves. Both pages set it from /api/meta.
export interface LogoInfo {
  custom: boolean
  v?: string
  mark: BuiltinMark
  animation: string // assemble | rise | pulse | spin | none
}

export const brand: LogoInfo = { custom: false, mark: 'rose', animation: 'assemble' }

export function setBrand(l?: Partial<LogoInfo> | null) {
  brand.custom = !!l?.custom
  brand.v = l?.v
  brand.mark = builtinMark(l?.mark)
  brand.animation = l?.animation || 'assemble'
  tabIcon()
}

// tabIcon puts the lantern in the browser's tab while the Silent Night look shows it; every other look
// keeps the icon the panel serves. Called when the logo or the look changes.
export function tabIcon() {
  const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) return
  const href = !brand.custom && brand.mark === 'rose' && markShown() === 'lantern' ? '/favicon-lantern.svg' : '/brand/icon'
  if (link.getAttribute('href') !== href) link.setAttribute('href', href)
}

export const logoSrc = () => (brand.custom ? `/brand/logo?v=${encodeURIComponent(brand.v || '')}` : '')

// animClass is what moves a logo: a built-in mark's own classes when its pieces assemble (mark.css),
// otherwise a movement of the whole logo; "still" and "none" move nothing.
export function animClass(mode: MarkMode, anim = brand.animation): string {
  if (mode === 'still' || anim === 'none') return ''
  if (anim === 'assemble') return brand.custom ? `lg-rise lg-${mode}` : `umb-${mode}`
  return `lg-${anim} lg-${mode}`
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

// transition runs update() as a view transition where the browser has them, and plainly where it
// does not. A transition the browser skips or aborts (a hidden tab, another one starting) still
// applies the update; its rejected promises are expected and absorbed here.
export function transition(update: () => unknown): Promise<void> {
  if (!('startViewTransition' in document)) return Promise.resolve(update()).then(() => undefined)
  const vt = document.startViewTransition(() => update() as Promise<void> | void)
  vt.ready.catch(() => undefined)
  vt.updateCallbackDone.catch(() => undefined)
  return vt.finished.catch(() => undefined)
}

// openInto plays the sign-in transition: the logo opens - a built-in mark's pieces fly outward, any
// other logo grows and fades - then the page that update() builds spreads out of it: as a growing
// octagon from the umbrella (its canopy's shape), as a circle - a rising moon - from the rose or any
// other logo. Without view transitions, with reduced motion or with the animation turned off, update()
// just runs. load runs alongside the opening (fetch the new page's data there).
export async function openInto<T>(mark: Element | null, load: Promise<T>, update: (data: T) => void | Promise<void>): Promise<void> {
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
  if (!mark || reduced || !('startViewTransition' in document) || brand.animation === 'none') {
    await update(await load)
    return
  }
  const wedges = mark.classList.contains('umb-mark') && !brand.custom && brand.animation === 'assemble'
  const r = mark.getBoundingClientRect()
  const root = document.documentElement
  root.style.setProperty('--vx', `${Math.round(r.left + r.width / 2)}px`)
  root.style.setProperty('--vy', `${Math.round(r.top + r.height / 2)}px`)
  mark.classList.remove('umb-once', 'umb-loop', 'lg-once', 'lg-loop')
  mark.classList.add(wedges ? 'umb-open' : 'lg-open')
  const [data] = await Promise.all([load, sleep(380)])
  root.classList.add('vt-open')
  if (!wedges || brand.mark !== 'umbrella') root.classList.add('vt-circle')
  try {
    await transition(() => update(data))
  } finally {
    root.classList.remove('vt-open', 'vt-circle')
  }
}
