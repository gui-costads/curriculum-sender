// The API's limits for POST /api/resume/import, checked before uploading so
// the Owner gets the answer at once (the API checks again).
export const MAX_IMPORT_FILES = 5;
export const MAX_IMPORT_FILE_BYTES = 10 * 1024 * 1024;

export interface FileProblem {
  message: string;
  details: string[];
}

/** Why these files cannot be sent, or null when they can. */
export function checkImportFiles(
  files: readonly Pick<File, 'name' | 'size'>[],
): FileProblem | null {
  if (files.length === 0) {
    return { message: 'Escolha ao menos um arquivo PDF ou DOCX.', details: [] };
  }
  if (files.length > MAX_IMPORT_FILES) {
    return { message: `Envie até ${MAX_IMPORT_FILES} arquivos por vez.`, details: [] };
  }
  const tooBig = files.filter((f) => f.size > MAX_IMPORT_FILE_BYTES).map((f) => f.name);
  if (tooBig.length) {
    return { message: 'Cada arquivo pode ter até 10 MiB.', details: tooBig };
  }
  return null;
}
