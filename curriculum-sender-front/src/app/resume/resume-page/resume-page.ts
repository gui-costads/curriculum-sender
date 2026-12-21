import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { form, submit } from '@angular/forms/signals';
import { firstValueFrom } from 'rxjs';
import { ResumeVersion } from '../../api/api.models';
import { ApiService, apiError } from '../../api/api.service';
import { llmErrorMessage } from '../../api/llm-errors';
import { PageHeader } from '../../shared/ui/page-header';
import { ProblemBox } from '../../shared/ui/problem-box';
import { EditableResume, emptyResume, fromEditable, toEditable } from '../editable';
import { CertificationFields } from '../editor/certification-fields';
import { EducationFields } from '../editor/education-fields';
import { ExperienceFields } from '../editor/experience-fields';
import { IdentityFields } from '../editor/identity-fields';
import { LanguageFields } from '../editor/language-fields';
import { SkillsFields } from '../editor/skills-fields';
import { checkImportFiles } from '../import-files';
import { ImportPanel } from '../import-panel/import-panel';
import { resumeSchema } from '../resume-schema';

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

/**
 * The base resume page. It owns the state and talks to the API: load the
 * active version, import PDF/DOCX as a draft, save a new version. Each part
 * of the form is its own component that receives its piece of the form
 * (a FieldTree) and edits it; none of them knows the API.
 *
 * An import never saves: the Owner reviews the draft first, because the base
 * is what every tailored resume is checked against.
 */
@Component({
  selector: 'app-resume-page',
  imports: [
    DatePipe,
    PageHeader,
    ProblemBox,
    ImportPanel,
    IdentityFields,
    SkillsFields,
    ExperienceFields,
    EducationFields,
    CertificationFields,
    LanguageFields,
  ],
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

  protected async importFiles(files: File[]): Promise<void> {
    if (this.importing()) {
      return;
    }
    this.status.set(null);
    this.problem.set(checkImportFiles(files));
    if (this.problem()) {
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
