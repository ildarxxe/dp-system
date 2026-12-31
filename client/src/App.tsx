import { useState } from 'react';
import { ActionSelector } from './components/ActionSelector';
import { DropZone } from './components/DropZone';
import { TaskStatus } from './components/TaskStatus';
import { useVideoTask } from './hooks/useVideoTask';
import type { VideoAction } from './types';

const App = () => {
  const [file, setFile] = useState<File | null>(null);
  const [action, setAction] = useState<VideoAction | null>(null);
  const { uploading, taskId, status, progress, resultMessage, start } = useVideoTask();

  const handleUpload = () => {
    if (file && action) start(file, action);
  };

  return (
    <div className="container">
      <header className="hero">
        <h1>Облачный Конвертер</h1>
        <p>Безопасная и быстрая обработка медиа прямо в вашем браузере.</p>
      </header>

      <main>
        <div className="upload-card">
          <DropZone file={file} onSelect={setFile} />
          <ActionSelector selected={action} onSelect={setAction} />

          <button className="upload-btn" disabled={!file || uploading || !action} onClick={handleUpload}>
            {uploading ? 'Обработка...' : 'Загрузить файл'}
          </button>

          {taskId && (
            <TaskStatus taskId={taskId} status={status} progress={progress} resultMessage={resultMessage} />
          )}
        </div>
      </main>
    </div>
  );
};

export default App;
