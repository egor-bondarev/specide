'use client';

import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
  ChevronDown,
  Check,
  CloudUpload,
  FileText,
  GitBranch,
  GitCommitHorizontal,
  History,
  LoaderCircle,
  RefreshCw,
} from 'lucide-react';
import type {
  DocumentSummary,
  GitPushResult,
  GitStatus,
} from '@specide/schema';
import { api } from '../lib/api';
import { WorkbenchDropdown } from './workbench-dropdown';

export function pushLabel(status?: GitStatus) {
  if (status?.push?.published === false) return 'Опубликовать';
  const ahead = status?.push?.ahead;
  return ahead === undefined ? 'Push' : 'Push (' + ahead + ')';
}

export function sendGitPush(status: GitStatus) {
  return api<GitPushResult>('/git/push', {
    method: 'POST',
    body: JSON.stringify({
      expectedHead: status.head,
      targetToken: status.push?.token,
    }),
  });
}

interface Props {
  status?: GitStatus;
  description: string;
  onDescriptionChange: (value: string) => void;
  loadError?: string;
  documents: DocumentSummary[];
  disabled: boolean;
  dirty: boolean;
  commitBlocked?: string;
  onCommit: () => void;
  onBusy: (value: boolean) => void;
  onOpen: (tab: 'changes' | 'history', path?: string) => void;
  onBranchChanged: () => void;
}

export function GitSidebar({
  status,
  description,
  onDescriptionChange,
  loadError,
  documents,
  disabled,
  dirty,
  commitBlocked,
  onCommit,
  onBusy,
  onOpen,
  onBranchChanged,
}: Props) {
  const client = useQueryClient();
  const [busy, setBusy] = useState<'refresh' | 'push' | 'branch' | null>(null);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const target = status?.push;
  const locked = disabled || busy !== null;
  const canSwitch = status?.canSwitchBranch && !status.recoveryRequired;
  const uncommitted =
    dirty || !!status?.changes.length || !!status?.hasStagedChanges;
  const pushReason = uncommitted
    ? 'Перед Push зафиксируйте изменения.'
    : target?.behind
      ? 'Удаленная ветка опережает локальную. Сначала согласуйте изменения через Git.'
      : target?.ahead === 0
        ? 'Нет коммитов для отправки.'
        : target?.reason;

  async function run(
    kind: NonNullable<typeof busy>,
    action: () => Promise<void>,
  ) {
    if (locked) return;
    setBusy(kind);
    onBusy(true);
    setError('');
    setMessage('');
    try {
      await action();
    } catch (cause) {
      setError(
        cause instanceof Error ? cause.message : 'Операция Git не завершена.',
      );
      void client.invalidateQueries({ queryKey: ['git', 'status'] });
    } finally {
      setBusy(null);
      onBusy(false);
    }
  }

  function switchBranch(branch: string) {
    if (!canSwitch || dirty || !branch || locked) return;
    void run('branch', async () => {
      await api('/git/branch', {
        method: 'POST',
        body: JSON.stringify({ branch, create: false }),
      });
      onBranchChanged();
    });
  }

  return (
    <aside className="repository-sidebar" aria-label="Git">
      <div className="repository-toolbar">
        {canSwitch ? (
          <WorkbenchDropdown
            className="branch-menu"
            label={'Выбрать ветку: ' + (status.branch ?? 'Отдельный HEAD')}
            disabled={locked}
            trigger={
              <>
                <GitBranch size={15} />
                <span>{status.branch ?? 'Отдельный HEAD'}</span>
                <ChevronDown size={13} />
              </>
            }
          >
            {(close) =>
              status.branches?.map((branch) => (
                <button
                  type="button"
                  key={branch}
                  aria-current={branch === status.branch || undefined}
                  disabled={locked || dirty}
                  onClick={() => {
                    close();
                    if (branch !== status.branch) switchBranch(branch);
                  }}
                >
                  <span>{branch}</span>
                  {branch === status.branch && <Check size={15} />}
                </button>
              ))
            }
          </WorkbenchDropdown>
        ) : (
          <span className="repository-branch">
            <GitBranch size={15} />
            {status?.branch ?? 'Git'}
          </span>
        )}
        <button
          className="icon-button"
          title="Обновить Git"
          aria-label="Обновить Git"
          disabled={locked || (!status?.available && !loadError)}
          onClick={() =>
            void run('refresh', async () => {
              client.setQueryData(
                ['git', 'status'],
                status?.available
                  ? await api<GitStatus>('/git/refresh', { method: 'POST' })
                  : await api<GitStatus>('/git/status'),
              );
              setMessage('Состояние Git обновлено.');
            })
          }
        >
          {busy === 'refresh' ? (
            <LoaderCircle size={15} className="spin" />
          ) : (
            <RefreshCw size={15} />
          )}
        </button>
        <button
          className="icon-button"
          title="История коммитов"
          aria-label="История коммитов"
          disabled={locked || !status?.available}
          onClick={() => onOpen('history')}
        >
          <History size={16} />
        </button>
      </div>
      {status?.available ? (
        <>
          <div className="repository-count">
            Изменено файлов: {status.changes.length}
          </div>
          <ul className="repository-files">
            {status.changes.map((change) => (
              <li key={change.path}>
                <button
                  type="button"
                  disabled={locked}
                  onClick={() => onOpen('changes', change.path)}
                >
                  <FileText size={14} />
                  <span>
                    {documents.find((doc) => doc.path === change.path)?.metadata
                      .title ?? change.path.split('/').at(-1)}
                  </span>
                  <span
                    className="file-mark"
                    title={
                      {
                        modified: 'Изменен',
                        added: 'Новый',
                        deleted: 'Удален',
                      }[change.kind]
                    }
                  >
                    {{ modified: 'M', added: '+', deleted: '−' }[change.kind]}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <label className="repository-description">
            <span>Описание коммита</span>
            <textarea
              rows={2}
              maxLength={2000}
              value={description}
              disabled={locked}
              onChange={(event) => onDescriptionChange(event.target.value)}
            />
          </label>
          <div className="repository-actions">
            <button
              className="secondary-button"
              title={
                commitBlocked ??
                (dirty
                  ? 'Сохранить черновик и открыть diff'
                  : 'Открыть diff для коммита')
              }
              disabled={
                locked ||
                !!commitBlocked ||
                (!dirty && !status.changes.length) ||
                status.hasStagedChanges ||
                status.recoveryRequired
              }
              onClick={onCommit}
            >
              <GitCommitHorizontal size={15} />
              Commit
            </button>
            <button
              className="save-button"
              aria-busy={busy === 'push'}
              title={
                pushReason ??
                (target?.remote && target.branch
                  ? target.remote + '/' + target.branch
                  : undefined)
              }
              disabled={
                locked ||
                !target?.available ||
                !!pushReason ||
                status.recoveryRequired
              }
              onClick={() => {
                if (
                  !window.confirm(
                    'Отправить коммиты текущей ветки в ' +
                      target?.remote +
                      '/' +
                      target?.branch +
                      '?',
                  )
                )
                  return;
                void run('push', async () => {
                  const result = await sendGitPush(status);
                  setMessage(
                    'Отправлено в ' + result.remote + '/' + result.branch,
                  );
                  await client.invalidateQueries({
                    queryKey: ['git', 'status'],
                  });
                });
              }}
            >
              {busy === 'push' ? (
                <LoaderCircle size={15} className="spin" />
              ) : target?.published !== false ? (
                <CloudUpload size={15} />
              ) : null}{' '}
              {pushLabel(status)}
            </button>
          </div>
          {!!target?.behind && (
            <p className="repository-note">
              Входящих коммитов: {target.behind}
            </p>
          )}
          {status.hasStagedChanges && (
            <p className="repository-note">
              В индексе есть изменения. Commit из приложения недоступен.
            </p>
          )}
          {commitBlocked && <p className="repository-note">{commitBlocked}</p>}
          {!target?.available && target?.reason && (
            <p className="repository-note">{target.reason}</p>
          )}
        </>
      ) : (
        <p className="repository-note">{status?.reason ?? 'Загрузка Git…'}</p>
      )}
      {(error || loadError) && (
        <p className="repository-note repository-error" role="alert">
          {error || loadError}
        </p>
      )}
      {message && (
        <p className="repository-note" role="status">
          {message}
        </p>
      )}
    </aside>
  );
}
