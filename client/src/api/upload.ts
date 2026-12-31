import type { CompletedPart, VideoAction } from '../types';

const CHUNK_SIZE = 5 * 1024 * 1024;

const request = async (url: string, init: RequestInit, errorTitle: string) => {
  const response = await fetch(url, { method: 'POST', ...init });
  if (!response.ok) {
    const text = await response.text();
    throw new Error(`${errorTitle} (${response.status}): ${text || 'пустой ответ'}`);
  }
  return response;
};

export const initUpload = async (file: File): Promise<{ upload_id: string; task_id: number }> => {
  const body = new FormData();
  body.append('file_name', file.name);

  const response = await request('/api/v1/upload', { body }, 'Ошибка инициализации');
  return response.json();
};

export const uploadChunks = async (
  file: File,
  uploadId: string,
  onPart: (part: number, total: number) => void,
): Promise<CompletedPart[]> => {
  const total = Math.ceil(file.size / CHUNK_SIZE);
  const parts: CompletedPart[] = [];

  for (let part = 1; part <= total; part++) {
    const start = (part - 1) * CHUNK_SIZE;
    const chunk = file.slice(start, Math.min(start + CHUNK_SIZE, file.size));

    const body = new FormData();
    body.append('file', chunk);
    body.append('file_name', file.name);
    body.append('file_size', chunk.size.toString());
    body.append('upload_id', uploadId);
    body.append('part_number', part.toString());

    const response = await request('/api/v1/upload/continue', { body }, `Ошибка части ${part}`);
    const { e_tag } = await response.json();
    parts.push({ e_tag, part_number: part });
    onPart(part, total);
  }

  return parts;
};

export const finishUpload = async (
  file: File,
  uploadId: string,
  taskId: number,
  parts: CompletedPart[],
  action: VideoAction,
) => {
  await request(
    '/api/v1/upload/finish',
    {
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        upload_id: uploadId,
        task_id: taskId,
        file_name: file.name,
        parts,
        action,
        size: file.size,
      }),
    },
    'Ошибка финализации',
  );
};
