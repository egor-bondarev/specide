'use client';

import { useEffect, useRef, useState, type FormEvent } from 'react';
import {
  Check,
  ChevronDown,
  ChevronRight,
  FileText,
  Folder,
  FolderPlus,
  LoaderCircle,
  X,
} from 'lucide-react';
import {
  createFolderSchema,
  type DocumentSummary,
  type GitChange,
} from '@specide/schema';
import { api } from '../lib/api';
import { WorkbenchDropdown } from './workbench-dropdown';

export const SYSTEM_FOLDER = 'requirements/system';

export function folderLabel(path: string) {
  return path === SYSTEM_FOLDER
    ? 'Корневая папка требований'
    : path.replace(/^requirements\/system\//, '');
}

export function FolderPicker({
  label,
  folders,
  value,
  disabled,
  onChange,
}: {
  label: string;
  folders: string[];
  value: string;
  disabled: boolean;
  onChange: (path: string) => void;
}) {
  return (
    <>
      <span className="create-field-label">{label}</span>
      <WorkbenchDropdown
        className="folder-picker"
        label={label + ': ' + folderLabel(value)}
        disabled={disabled}
        trigger={
          <>
            <Folder size={15} />
            <span>{folderLabel(value)}</span>
            <ChevronDown size={14} />
          </>
        }
      >
        {(close) =>
          [...new Set([SYSTEM_FOLDER, ...folders, value])].map((path) => (
            <button
              type="button"
              key={path}
              aria-current={path === value || undefined}
              onClick={() => {
                onChange(path);
                close();
              }}
            >
              <span>{folderLabel(path)}</span>
              {path === value && <Check size={15} />}
            </button>
          ))
        }
      </WorkbenchDropdown>
    </>
  );
}

export function folderTrail(path: string) {
  const parts = path.split('/').filter(Boolean);
  const start =
    path === SYSTEM_FOLDER || path.startsWith(SYSTEM_FOLDER + '/') ? 2 : 0;
  return parts.slice(start).map((name, index) => ({
    name,
    path: parts.slice(0, start + index + 1).join('/'),
  }));
}

interface Node {
  children: Map<string, { name: string; node: Node }>;
  docs: DocumentSummary[];
}

function node(): Node {
  return { children: new Map(), docs: [] };
}

export function DocumentTree({
  documents,
  folders,
  selected,
  selectedFolder,
  changes,
  disabled,
  onSelect,
  onFolder,
}: {
  documents: DocumentSummary[];
  folders: string[];
  selected: string | null;
  selectedFolder: string;
  changes: GitChange[];
  disabled: boolean;
  onSelect: (id: string) => void;
  onFolder: (path: string) => void;
}) {
  const root = node();
  function ensure(path: string) {
    let parent = root;
    for (const part of folderTrail(path)) {
      if (!parent.children.has(part.path))
        parent.children.set(part.path, { name: part.name, node: node() });
      parent = parent.children.get(part.path)!.node;
    }
    return parent;
  }
  folders.forEach(ensure);
  documents.forEach((doc) =>
    ensure(doc.path.split('/').slice(0, -1).join('/')).docs.push(doc),
  );
  const marks = new Map(changes.map((change) => [change.path, change.kind]));
  function render(value: Node) {
    return (
      <>
        {[...value.children]
          .sort(([, a], [, b]) => a.name.localeCompare(b.name))
          .map(([path, folder]) => (
            <details key={path} data-folder={path} open>
              <summary
                aria-current={selectedFolder === path ? 'location' : undefined}
                onClick={() => onFolder(path)}
              >
                <ChevronRight size={13} />
                <Folder size={15} />
                <span>{folder.name}</span>
              </summary>
              <div className="tree-children">{render(folder.node)}</div>
            </details>
          ))}
        {value.docs.map((doc) => {
          const mark = marks.get(doc.path);
          return (
            <button
              type="button"
              key={doc.path}
              className={
                'tree-document' +
                (doc.metadata.id === selected ? ' selected' : '')
              }
              aria-current={doc.metadata.id === selected ? 'page' : undefined}
              disabled={disabled}
              onClick={() => onSelect(doc.metadata.id)}
            >
              <FileText size={14} />
              <span>{doc.metadata.title}</span>
              {mark && (
                <span
                  className="file-mark"
                  title={
                    { modified: 'Изменен', added: 'Новый', deleted: 'Удален' }[
                      mark
                    ]
                  }
                >
                  {{ modified: 'M', added: '+', deleted: '−' }[mark]}
                </span>
              )}
            </button>
          );
        })}
      </>
    );
  }
  return render(root);
}

export function CreateFolderDialog({
  folders,
  initialFolder,
  onClose,
  onCreated,
}: {
  folders: string[];
  initialFolder: string;
  onClose: () => void;
  onCreated: (path: string) => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const [name, setName] = useState('');
  const [parent, setParent] = useState(initialFolder);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    const dialog = ref.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const input = createFolderSchema.safeParse({ name, parent });
    if (!input.success) {
      setError('Укажите допустимое название папки.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const result = await api<{ path: string }>('/folders', {
        method: 'POST',
        body: JSON.stringify(input.data),
      });
      onCreated(result.path);
    } catch (cause) {
      setError(
        cause instanceof Error ? cause.message : 'Не удалось создать папку.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <dialog
      ref={ref}
      className="create-dialog"
      aria-labelledby="folder-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) onClose();
      }}
    >
      <form onSubmit={(event) => void submit(event)}>
        <div className="create-dialog-header">
          <FolderPlus size={19} />
          <h2 id="folder-title">Новая папка</h2>
          <button
            type="button"
            className="icon-button"
            title="Закрыть"
            aria-label="Закрыть"
            disabled={busy}
            onClick={onClose}
          >
            <X size={18} />
          </button>
        </div>
        <div className="create-dialog-fields">
          <label htmlFor="folder-name">Название папки</label>
          <input
            id="folder-name"
            autoFocus
            required
            maxLength={120}
            value={name}
            disabled={busy}
            onChange={(event) => setName(event.target.value)}
          />
          <FolderPicker
            label="Расположение"
            folders={folders}
            value={parent}
            disabled={busy}
            onChange={setParent}
          />
        </div>
        {error && (
          <p className="create-dialog-error" role="alert">
            {error}
          </p>
        )}
        <div className="create-dialog-footer">
          <button
            type="button"
            className="secondary-button"
            disabled={busy}
            onClick={onClose}
          >
            Отмена
          </button>
          <button
            className="save-button"
            type="submit"
            disabled={busy || !name.trim()}
          >
            {busy ? (
              <LoaderCircle className="spin" size={15} />
            ) : (
              <FolderPlus size={15} />
            )}
            Создать папку
          </button>
        </div>
      </form>
    </dialog>
  );
}
