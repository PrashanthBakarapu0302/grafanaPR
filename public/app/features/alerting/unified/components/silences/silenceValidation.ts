import { addDurationToDate, parseDuration } from '@grafana/data';
import { t } from '@grafana/i18n';
import { MatcherOperator } from 'app/plugins/datasource/alertmanager/types';

import { type MatcherFieldValue } from '../../types/silence-form';

const LONG_SILENCE_DAYS = 30;
const COMMENT_MIN_LENGTH = 3;
const COMMENT_MAX_LENGTH = 1024;

/**
 * Length of a duration in milliseconds, measured from a fixed reference date.
 * Calendar units (months, years) vary in length, so both sides of a comparison use the same reference.
 */
function durationLengthMs(duration: ReturnType<typeof parseDuration>, reference: Date): number {
  return addDurationToDate(reference, duration).getTime() - reference.getTime();
}

export function validateDuration(value: string): string | undefined {
  if (!value.trim()) {
    return t('alerting.silence-validation.duration-required', 'Required field');
  }

  const parsed = parseDuration(value);
  if (Object.keys(parsed).length === 0) {
    return t(
      'alerting.silence-validation.duration-invalid',
      'Invalid duration. Valid example: 1d 4h (Available units: y, M, w, d, h, m, s)'
    );
  }

  const reference = new Date();
  const lengthMs = durationLengthMs(parsed, reference);
  const minMs = durationLengthMs({ minutes: 1 }, reference);
  const maxMs = durationLengthMs({ years: 1 }, reference);

  if (lengthMs < minMs) {
    return t('alerting.silence-validation.duration-too-short', 'Duration must be at least 1 minute');
  }
  if (lengthMs > maxMs) {
    return t('alerting.silence-validation.duration-too-long', 'Duration must be at most 1 year');
  }

  return undefined;
}

export function validateMatcherRegex(matcher: MatcherFieldValue): string | undefined {
  const isRegexOperator = matcher.operator === MatcherOperator.regex || matcher.operator === MatcherOperator.notRegex;
  if (!isRegexOperator) {
    return undefined;
  }

  try {
    new RegExp(matcher.value);
    return undefined;
  } catch {
    return t('alerting.silence-validation.matcher-invalid-regex', 'Invalid regular expression');
  }
}

/**
 * Returns the indexes of later matchers that repeat an earlier one (same name, operator and value).
 * Rows without a name are skipped, since they are not submitted.
 */
export function findDuplicateMatchers(matchers: MatcherFieldValue[]): number[] {
  const seen = new Set<string>();
  const duplicates: number[] = [];

  matchers.forEach((matcher, index) => {
    if (!matcher.name) {
      return;
    }

    const key = JSON.stringify([matcher.name, matcher.operator, matcher.value]);
    if (seen.has(key)) {
      duplicates.push(index);
    } else {
      seen.add(key);
    }
  });

  return duplicates;
}

export function isLongSilence(duration: string): boolean {
  const parsed = parseDuration(duration);
  if (Object.keys(parsed).length === 0) {
    return false;
  }

  const reference = new Date();
  return durationLengthMs(parsed, reference) > durationLengthMs({ days: LONG_SILENCE_DAYS }, reference);
}

export function validateComment(value: string): string | undefined {
  const length = value.trim().length;

  if (length < COMMENT_MIN_LENGTH) {
    return t('alerting.silence-validation.comment-too-short', 'Comment must be at least 3 characters');
  }
  if (length > COMMENT_MAX_LENGTH) {
    return t('alerting.silence-validation.comment-too-long', 'Comment must be at most 1024 characters');
  }

  return undefined;
}
