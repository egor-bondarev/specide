// Builds the file tree for the left panel from the flat list the API returns.

export type FileNode = { kind: "file"; name: string; path: string };
export type FolderNode = { kind: "folder"; name: string; path: string; children: TreeNode[] };
export type TreeNode = FileNode | FolderNode;

const collator = new Intl.Collator("ru", { numeric: true, sensitivity: "base" });

/** buildTree nests paths into folders; folders come first, then files, each sorted by name. */
export function buildTree(paths: string[]): TreeNode[] {
  const root: FolderNode = { kind: "folder", name: "", path: "", children: [] };
  for (const path of paths) {
    const parts = path.split("/");
    let folder = root;
    parts.slice(0, -1).forEach((name, i) => {
      const folderPath = parts.slice(0, i + 1).join("/");
      let next = folder.children.find((c): c is FolderNode => c.kind === "folder" && c.name === name);
      if (!next) {
        next = { kind: "folder", name, path: folderPath, children: [] };
        folder.children.push(next);
      }
      folder = next;
    });
    folder.children.push({ kind: "file", name: parts[parts.length - 1], path });
  }
  sort(root);
  return root.children;
}

function sort(folder: FolderNode) {
  folder.children.sort((a, b) => (a.kind === b.kind ? collator.compare(a.name, b.name) : a.kind === "folder" ? -1 : 1));
  for (const child of folder.children) if (child.kind === "folder") sort(child);
}

/** ancestors returns the folder paths that contain path, outermost first. */
export function ancestors(path: string): string[] {
  const parts = path.split("/").slice(0, -1);
  return parts.map((_, i) => parts.slice(0, i + 1).join("/"));
}
