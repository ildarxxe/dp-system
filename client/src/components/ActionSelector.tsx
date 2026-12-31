import type { VideoAction } from '../types';

const ACTIONS: { value: VideoAction; title: string; description: string }[] = [
  { value: 'compress', title: 'Сжать', description: 'Уменьшить размер файла' },
  { value: 'mp4', title: 'В MP4', description: 'Конвертировать в MP4' },
];

interface ActionSelectorProps {
  selected: VideoAction | null;
  onSelect: (action: VideoAction) => void;
}

export const ActionSelector = ({ selected, onSelect }: ActionSelectorProps) => (
  <div className="action-selector">
    {ACTIONS.map(({ value, title, description }) => (
      <div
        key={value}
        className={`action-option ${selected === value ? 'active' : ''}`}
        onClick={() => onSelect(value)}
      >
        <h3>{title}</h3>
        <p>{description}</p>
      </div>
    ))}
  </div>
);
