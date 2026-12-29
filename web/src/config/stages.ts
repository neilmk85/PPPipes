// Winding 2 and Coating 2 are not used in the factory at present.
// Set SHOW_STAGE_2 to true to bring them back on every screen.
export const SHOW_STAGE_2 = false

export const stageVisible = (key: string): boolean =>
  SHOW_STAGE_2 || !/^(winding|coating)_?2(rate)?$/i.test(key)
