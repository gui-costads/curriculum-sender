import { LlmErrorCode } from './llm-errors';

// The API's JSON, mirrored by hand from CLAUDE.md (the single source).
// Interfaces only describe shapes: they vanish at compile time, so the app
// trusts the API to send this format (it is our own API, same origin).

export interface Link {
  label: string;
  url: string;
}

export interface Contact {
  email: string;
  phone: string;
  location: string;
  links: Link[];
}

/** "YYYY-MM"; endDate null = current job. */
export interface Experience<H = string> {
  company: string;
  role: string;
  startDate: string;
  endDate: string | null;
  highlights: H[];
}

/** Something built outside the listed jobs; url may be "". */
export interface Project<H = string> {
  name: string;
  url: string;
  highlights: H[];
}

export interface Education {
  institution: string;
  degree: string;
  startDate: string;
  endDate: string;
}

export interface Certification {
  name: string;
  issuer: string;
  date: string;
}

export interface Language {
  name: string;
  level: string;
}

/** The base resume. H is the highlight type: text, or a TailoredHighlight. */
export interface Resume<H = string> {
  name: string;
  headline: string;
  summary: string;
  contact: Contact;
  skills: string[];
  experiences: Experience<H>[];
  projects: Project<H>[];
  education: Education[];
  certifications: Certification[];
  languages: Language[];
}

/** source = index of the original highlight in the same experience. */
export interface TailoredHighlight {
  text: string;
  source: number;
}

export type TailoredContent = Resume<TailoredHighlight>;

export interface ResumeVersion {
  version: number;
  createdAt: string;
  resume: Resume;
}

export interface JobPosting {
  id: string;
  url: string;
  title: string;
  company: string;
  createdAt: string;
}

export interface TailoredResume {
  id: string;
  resumeVersion: number;
  jobDescription: string;
  createdAt: string;
  resume: TailoredContent;
  /** Only in GET /api/jobs/{id}. */
  coverage?: JobCoverage;
  /** Absent for tailored resumes saved before usage was recorded. */
  usage?: LlmUsage;
  /** Only in GET /api/jobs/{id}: the latest cover letter, when there is one. */
  coverLetter?: CoverLetter;
}

/**
 * A cover letter written from a tailored resume. Each paragraph cites the
 * base highlights it draws on (experience and highlight indexes of the
 * ResumeVersion used); the API checked that it states nothing else.
 */
export interface CoverLetter {
  id: string;
  createdAt: string;
  paragraphs: LetterParagraph[];
  usage?: LlmUsage;
}

export interface LetterParagraph {
  text: string;
  /** Each one has either an experience or a project index. */
  sources: { experience?: number; project?: number; highlight: number }[];
}

/**
 * One message of the chat about a tailored resume. The chat itself changes
 * nothing and is not saved, so the page sends the whole conversation each time.
 */
export interface ChatMessage {
  role: 'user' | 'assistant';
  text: string;
}

/** Names an experience of the base resume. */
export interface ExperienceRef {
  company: string;
  role: string;
  startDate: string;
}

/** Something the chat offers to add to the base: a skill, or a highlight when it has an experience. */
export interface Suggestion {
  text: string;
  experience?: ExperienceRef;
  /** Names and numbers the Owner did not say: to be checked before adding. */
  unstated: string[];
}

export interface AddedHighlight {
  text: string;
  experience: ExperienceRef;
}

/** POST /api/resume/additions: facts the Owner confirmed. */
export interface Additions {
  skills: string[];
  highlights: AddedHighlight[];
}

export interface ChatAnswer {
  answer: string;
  suggestions: Suggestion[];
  usage?: LlmUsage;
}

/** What a call to Claude consumed: a generation (summed over its attempts) or an import. */
export interface LlmUsage {
  model: string;
  inputTokens: number;
  outputTokens: number;
  /** Estimated cost in millionths of a dollar; null = price unknown. */
  costMicroUsd: number | null;
}

/**
 * The job's terms by where they are, computed by the API in Go (no LLM):
 * in the tailored resume, in the base only, missing from the base
 * (unmistakable technical terms) and names the base does not have (maybe a
 * technology, maybe the company or a city).
 */
/** GET/PUT /api/coverage/ignored-terms. */
export interface IgnoredTerms {
  terms: string[];
}

export interface JobCoverage {
  used: string[];
  unused: string[];
  missing: string[];
  unsure: string[];
}

export interface JobPostingList {
  jobPostings: JobPosting[];
}

/** Most recent first: the first tailored resume is the current one. */
export interface JobPostingDetail {
  jobPosting: JobPosting;
  tailoredResumes: TailoredResume[];
}

/** POST /api/jobs: description = job text pasted by the Owner (optional). */
export interface CreateJobRequest {
  url: string;
  description?: string;
  /** Answers to the questions of POST /api/jobs/questions (optional). */
  guidance?: Guidance[];
}

/** An answered question: it steers the rewrite, it cannot add facts. */
export interface Guidance {
  question: string;
  answer: string;
}

/** POST /api/jobs/questions: what Claude wants to know; [] = no doubts. */
export interface JobQuestions {
  questions: { question: string; reason: string }[];
  usage?: LlmUsage;
}

export interface CreateJobResponse {
  jobPosting: JobPosting;
  tailoredResume: TailoredResume;
}

/** POST /api/resume/import: a ResumeDraft (nothing saved) and what it still lacks. */
export interface ImportResult {
  resume: Resume;
  problems: string[];
  /** What the import cost; absent when unknown. */
  usage?: LlmUsage;
}

/** GET /api/usage/monthly: the Claude spend per UTC month, most recent first. */
export interface MonthlyUsageList {
  months: MonthlyUsage[];
  /** This month, counting answers that could not be used too: may be more than the month's line. */
  spentMicroUsd: number;
  limitMicroUsd: number;
}

export interface MonthlyUsage {
  /** YYYY-MM, UTC (like the Console's monthly spend). */
  month: string;
  generations: number;
  imports: number;
  coverLetters: number;
  chatAnswers: number;
  questionRounds: number;
  inputTokens: number;
  outputTokens: number;
  /** Sum of the known costs, in millionths of a dollar. */
  costMicroUsd: number;
  /** Entries left out of costMicroUsd (price unknown, or saved before costs were recorded). */
  unknownCost: number;
}

/** Codes the front branches on; the summary (error) is for people. */
export type ApiErrorCode =
  | 'job_unreadable'
  | 'job_invalid'
  | 'fabrication'
  | 'resume_not_found'
  | 'tailor_failed'
  | 'letter_failed'
  | 'chat_failed'
  | 'questions_failed'
  | LlmErrorCode;

/** A right password. The session comes only after the code. */
export interface PendingSignIn {
  email: string;
  /** Only while there is no second factor: what goes into the app. */
  setup?: SecondFactorSetup;
}

export interface SecondFactorSetup {
  key: string;
  /** Black squares as an SVG path, `size` units on each side. */
  qr: { size: number; path: string };
}

export interface SignedIn {
  email: string;
  /** Only after setting up the second factor; they cannot be read again. */
  recoveryCodes?: string[];
}

/** About the session and invitations: only app/session/ deals with them. */
export type SessionErrorCode =
  | 'signed_out'
  | 'credentials_invalid'
  | 'too_many_attempts'
  | 'busy'
  | 'code_invalid'
  | 'sign_in_expired'
  | 'invitation_invalid'
  | 'recovery_invalid'
  | 'password_short'
  | 'password_long'
  | 'password_common';

/** Every API error has this body. */
export interface ApiError {
  code?: ApiErrorCode | SessionErrorCode;
  error: string;
  details?: string[];
}

/** "Minha conta": who it is, where it is open and what happened lately. */
export interface Account {
  email: string;
  createdAt: string;
  recoveryCodesLeft: number;
  sessions: { createdAt: string; lastUsedAt: string; address?: string; current: boolean }[];
  /** The latest first; kinds in account/security-events.ts. */
  events: { at: string; kind: string; address: string }[];
}
