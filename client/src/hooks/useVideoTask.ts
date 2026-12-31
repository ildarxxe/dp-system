import { useEffect, useRef, useState } from 'react';
import { finishUpload, initUpload, uploadChunks } from '../api/upload';
import type { VideoAction } from '../types';

export const useVideoTask = () => {
  const [uploading, setUploading] = useState(false);
  const [taskId, setTaskId] = useState<number | null>(null);
  const [status, setStatus] = useState('Готов к загрузке');
  const [progress, setProgress] = useState(0);
  const [resultMessage, setResultMessage] = useState<string | null>(null);
  const socketRef = useRef<WebSocket | null>(null);

  useEffect(() => () => socketRef.current?.close(), []);

  const finish = (socket: WebSocket, nextStatus: string, message: string) => {
    setStatus(nextStatus);
    setResultMessage(message);
    setUploading(false);
    socket.close();
  };

  const listenProgress = (id: number) => {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const socket = new WebSocket(`${protocol}//${window.location.host}/ws?task_id=${id}`);
    socketRef.current = socket;

    socket.onmessage = ({ data: message }: MessageEvent<string>) => {
      const percent = message.match(/(\d+(?:\.\d+)?)%/);
      if (percent) setProgress(parseFloat(percent[1]));

      if (message.includes('готово')) {
        setProgress(100);
        finish(socket, 'Ваше видео готово', message);
      } else if (message.includes('ошибка')) {
        finish(socket, 'Ошибка обработки', message);
      } else {
        setStatus(message);
      }
    };

    socket.onerror = () => setStatus('Ошибка соединения WebSocket');
  };

  const start = async (file: File, action: VideoAction) => {
    setUploading(true);
    setStatus('Инициализация загрузки...');
    setProgress(0);
    setResultMessage(null);

    try {
      const { upload_id, task_id } = await initUpload(file);
      setTaskId(task_id);

      const parts = await uploadChunks(file, upload_id, (part, total) => {
        setStatus(`Загружено частей: ${part} из ${total}`);
        setProgress(Math.round((part / total) * 100));
      });

      setStatus('Финализация загрузки...');
      await finishUpload(file, upload_id, task_id, parts, action);

      setStatus('Загрузка завершена! Обработка...');
      listenProgress(task_id);
    } catch (error) {
      setStatus(`Ошибка: ${error instanceof Error ? error.message : 'Неизвестная ошибка'}`);
      setUploading(false);
    }
  };

  return { uploading, taskId, status, progress, resultMessage, start };
};
