interface TaskStatusProps {
  taskId: number;
  status: string;
  progress: number;
  resultMessage: string | null;
}

const ResultMessage = ({ message }: { message: string }) => {
  const url = message.match(/https?:\/\/\S+/)?.[0];
  if (!url) return <p>{message}</p>;

  const [text] = message.split('по этой ссылке:');
  return (
    <p>
      {text}
      <a href={url} target="_blank" rel="noopener noreferrer" className="result-link">
        по этой ссылке
      </a>
    </p>
  );
};

export const TaskStatus = ({ taskId, status, progress, resultMessage }: TaskStatusProps) => (
  <div className="status-container">
    <p className="task-id">ID Задачи: {taskId}</p>
    <div className="progress-bar">
      <div className="progress-fill" style={{ width: `${progress}%` }}></div>
    </div>
    <p className="status-text">{status}</p>

    {resultMessage && (
      <div className="result-area">
        <h4>Результат:</h4>
        <ResultMessage message={resultMessage} />
      </div>
    )}
  </div>
);
