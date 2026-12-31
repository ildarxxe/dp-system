import { useRef, useState } from 'react';
import type { ChangeEvent, DragEvent } from 'react';

interface DropZoneProps {
  file: File | null;
  onSelect: (file: File) => void;
}

export const DropZone = ({ file, onSelect }: DropZoneProps) => {
  const [isActive, setIsActive] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  const handleDrag = (event: DragEvent) => {
    event.preventDefault();
    event.stopPropagation();
    setIsActive(event.type !== 'dragleave');
  };

  const handleDrop = (event: DragEvent) => {
    event.preventDefault();
    event.stopPropagation();
    setIsActive(false);
    const dropped = event.dataTransfer.files[0];
    if (dropped) onSelect(dropped);
  };

  const handleChange = (event: ChangeEvent<HTMLInputElement>) => {
    const selected = event.target.files?.[0];
    if (selected) onSelect(selected);
  };

  return (
    <div
      className={`drop-zone ${isActive ? 'active' : ''}`}
      onDragEnter={handleDrag}
      onDragLeave={handleDrag}
      onDragOver={handleDrag}
      onDrop={handleDrop}
      onClick={() => inputRef.current?.click()}
    >
      <input ref={inputRef} type="file" className="file-input" onChange={handleChange} />
      <p>{file ? file.name : 'Перетащите файл или нажмите для выбора'}</p>
    </div>
  );
};
