import { checkImportFiles } from './import-files';

const file = (name: string, size: number) => ({ name, size });
const MiB = 1024 * 1024;

// The API's limits, checked before uploading (the API checks again).
describe('checkImportFiles', () => {
  it('accepts 1 to 5 files of up to 10 MiB', () => {
    expect(checkImportFiles([file('a.pdf', 10 * MiB)])).toBeNull();
    expect(checkImportFiles(Array.from({ length: 5 }, (_, i) => file(`${i}.pdf`, 1)))).toBeNull();
  });

  it('asks for at least one file', () => {
    expect(checkImportFiles([])?.message).toBe('Escolha ao menos um arquivo PDF ou DOCX.');
  });

  it('refuses more than 5 files', () => {
    const files = Array.from({ length: 6 }, (_, i) => file(`${i}.pdf`, 1));
    expect(checkImportFiles(files)?.message).toBe('Envie até 5 arquivos por vez.');
  });

  it('names each file over 10 MiB', () => {
    const problem = checkImportFiles([file('ok.pdf', 1), file('big.pdf', 10 * MiB + 1)]);
    expect(problem).toEqual({ message: 'Cada arquivo pode ter até 10 MiB.', details: ['big.pdf'] });
  });
});
