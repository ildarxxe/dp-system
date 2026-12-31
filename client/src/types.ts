export type VideoAction = 'compress' | 'mp4';

export interface CompletedPart {
  e_tag: string;
  part_number: number;
}
