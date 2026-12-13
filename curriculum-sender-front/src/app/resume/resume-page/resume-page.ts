import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { FormField, form, submit } from '@angular/forms/signals';
import { firstValueFrom } from 'rxjs';
import { ResumeVersion } from '../../api/api.models';
import { ApiService, apiError } from '../../api/api.service';
import { llmErrorMessage } from '../../api/llm-errors';
import { FieldErrors } from '../../shared/field-errors';
import { EditableResume, emptyResume, fromEditable, toEditable } from '../editable';
import { resumeSchema } from '../resume-schema';

// The API's limits, checked before uploading so the Owner gets the answer
// at once (the API checks again).
const MAX_FILES = 5;
const MAX_FILE_BYTES = 10 * 1024 * 1024;

const importErrors: Record<number, string> = {
  415: 'Só são aceitos arquivos PDF e DOCX.',
  422: 'Não consegui ler os arquivos.',
  413: 'Os arquivos passam do limite de envio.',
  502: 'O Claude não conseguiu converter os arquivos em currículo. Tente de novo.',
};

interface Problem {
  message: string;
  details: string[];
}

type List = 'skills' | 'experiences' | 'education' | 'certifications' | 'languages';

/**
 * The base resume: edit it, import PDF/DOCX into it as a draft, and save it
 * (each save is a new, immutable ResumeVersion). An import never saves: the
 * Owner reviews the draft first, because the base is what every tailored
 * resume is checked against.
 */
@Component({
  selector: 'app-resume-page',
  imports: [FormField, FieldErrors, DatePipe],
  templateUrl: './resume-page.html',
  styleUrl: './resume-page.css',
})
export class ResumePage {
  private readonly api = inject(ApiService);

  private readonly model = signal<EditableResume>(emptyResume());
  protected readonly resumeForm = form(this.model, resumeSchema);

  protected readonly loading = signal(true);
  protected readonly savedVersion = signal<ResumeVersion | null>(null);
  protected readonly saving = signal(false);
  protected readonly importing = signal(false);
  protected readonly status = signal<string | null>(null);
  protected readonly problem = signal<Problem | null>(null);
  protected readonly importNotice = signal<{ problems: string[] } | null>(null);
  private readonly files = signal<File[]>([]);

  constructor() {
    this.api.getResume().subscribe({
      next: (v) => {
        this.savedVersion.set(v);
        this.model.set(toEditable(v.resume));
        this.loading.set(false);
      },
      error: (err: unknown) => {
        this.loading.set(false);
        const notSaved = err instanceof HttpErrorResponse && err.status === 404;
        if (!notSaved) {
          this.problem.set({
            message: 'Não consegui carregar o currículo.',
            details: [apiError(err).error],
          });
        }
      },
    });
  }

  // --- lists ---

  protected addSkill() {
    this.update((m) => ({ ...m, skills: [...m.skills, ''] }));
  }
  protected addLink() {
    this.update((m) => ({
      ...m,
      contact: { ...m.contact, links: [...m.contact.links, { label: '', url: '' }] },
    }));
  }
  protected removeLink(i: number) {
    this.update((m) => ({
      ...m,
      contact: { ...m.contact, links: m.contact.links.filter((_, j) => j !== i) },
    }));
  }
  protected addExperience() {
    const blank = { company: '', role: '', startDate: '', endDate: '', highlights: [''] };
    this.update((m) => ({ ...m, experiences: [...m.experiences, blank] }));
  }
  protected addHighlight(exp: number) {
    this.updateExperience(exp, (e) => ({ ...e, highlights: [...e.highlights, ''] }));
  }
  protected removeHighlight(exp: number, i: number) {
    this.updateExperience(exp, (e) => ({
      ...e,
      highlights: e.highlights.filter((_, j) => j !== i),
    }));
  }
  protected addEducation() {
    this.update((m) => ({
      ...m,
      education: [...m.education, { institution: '', degree: '', startDate: '', endDate: '' }],
    }));
  }
  protected addCertification() {
    this.update((m) => ({
      ...m,
      certifications: [...m.certifications, { name: '', issuer: '', date: '' }],
    }));
  }
  protected addLanguage() {
    this.update((m) => ({ ...m, languages: [...m.languages, { name: '', level: '' }] }));
  }
  protected remove(list: List, i: number) {
    this.update((m) => ({ ...m, [list]: (m[list] as unknown[]).filter((_, j) => j !== i) }));
  }

  // The form is built around the model signal: changing the model is how
  // items are added or removed, and the form follows.
  private update(change: (m: EditableResume) => EditableResume) {
    this.model.update(change);
  }
  private updateExperience(
    i: number,
    change: (e: EditableResume['experiences'][number]) => EditableResume['experiences'][number],
  ) {
    this.update((m) => ({
      ...m,
      experiences: m.experiences.map((e, j) => (j === i ? change(e) : e)),
    }));
  }

  // --- save ---

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (this.saving()) {
      return;
    }
    this.status.set(null);
    this.problem.set(null);
    const valid = await submit(this.resumeForm, async () => {
      this.saving.set(true);
      try {
        const v = await firstValueFrom(this.api.saveResume(fromEditable(this.model())));
        this.savedVersion.set(v);
        this.model.set(toEditable(v.resume));
        this.importNotice.set(null);
        this.status.set(`Versão ${v.version} salva.`);
      } catch (err) {
        const body = apiError(err);
        this.problem.set({
          message: 'Não consegui salvar o currículo.',
          details: body.details ?? [body.error],
        });
      } finally {
        this.saving.set(false);
      }
      return undefined;
    });
    if (!valid) {
      this.problem.set({
        message: 'Corrija os campos marcados antes de salvar.',
        details: this.resumeForm()
          .errors()
          .map((e) => e.message ?? ''),
      });
    }
  }

  // --- import ---

  protected selectFiles(event: Event) {
    this.files.set([...((event.target as HTMLInputElement).files ?? [])]);
  }

  protected async importFiles(): Promise<void> {
    if (this.importing()) {
      return;
    }
    this.status.set(null);
    this.problem.set(null);
    const files = this.files();
    const tooBig = files.filter((f) => f.size > MAX_FILE_BYTES).map((f) => f.name);
    if (files.length === 0) {
      this.problem.set({ message: 'Escolha ao menos um arquivo PDF ou DOCX.', details: [] });
      return;
    }
    if (files.length > MAX_FILES) {
      this.problem.set({ message: `Envie até ${MAX_FILES} arquivos por vez.`, details: [] });
      return;
    }
    if (tooBig.length) {
      this.problem.set({ message: 'Cada arquivo pode ter até 10 MiB.', details: tooBig });
      return;
    }

    this.importing.set(true);
    try {
      const draft = await firstValueFrom(this.api.importResume(files));
      this.model.set(toEditable(draft.resume));
      this.importNotice.set({ problems: draft.problems });
    } catch (err) {
      const body = apiError(err);
      const status = err instanceof HttpErrorResponse ? err.status : 0;
      this.problem.set({
        message: llmErrorMessage(body.code) ?? importErrors[status] ?? body.error,
        details: body.details ?? [],
      });
    } finally {
      this.importing.set(false);
    }
  }
}
