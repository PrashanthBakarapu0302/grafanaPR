import { addDurationToDate, parseDuration } from '@grafana/data';
import { t } from '@grafana/i18n';
import { MatcherOperator } from 'app/plugins/datasource/alertmanager/types';

import { type MatcherFieldValue } from '../../types/silence-form';

const MIN_DURATION_MS = 60 * 1000;
const MAX_DURATION_MS = 365 * 24 * 60 * 60 * 1000;
const LONG_SILENCE_MS = 30 * 24 * 60 * 60 * 1000;

const MIN_COMMENT_LENGTH = 3;
const MAX_COMMENT_LENGTH = 1024;

const REGEX_OPERATORS: string[] = [MatcherOperator.regex, MatcherOperator.notRegex];

/**
 * Converts a duration string (for example "2h" or "1d 4h") to milliseconds.
 * Returns undefined when the string does not parse to any known unit.
 */
export function durationToMilliseconds(value: string): number | undefined {
  const parsed = parseDuration(value);
  if (Object.keys(parsed).length === 0) {
    return undefined;
  }
  const start = new Date(0);
  return addDurationToDate(start, parsed).valueOf() - start.valueOf();
}

/**
 * Validates the silence duration: it must parse, and be between 1 minute and 1 year.
 * Returns a translated message, or undefined when valid.
 */
export function validateDuration(value: string): string | undefined {
  const trimmed = value.trim();
  const ms = durationToMilliseconds(trimmed);

  if (ms === undefined) {
    return t(
      'alerting.silence-validation.duration-invalid',
      'Invalid duration. Valid example: 1d 4h (Available units: y, M, w, d, h, m, s)'
    );
  }
  if (ms < MIN_DURATION_MS) {
    return t('alerting.silence-validation.duration-too-short', 'Duration must be at least 1 minute');
  }
  if (ms > MAX_DURATION_MS) {
    return t('alerting.silence-validation.duration-too-long', 'Duration must be at most 1 year');
  }
  return undefined;
}

/**
 * Validates a matcher value. Only regex operators (=~ and !~) are checked: the value must compile as a regular expression.
 */
export function validateMatcherRegex(matcher: MatcherFieldValue): string | undefined {
  if (!REGEX_OPERATORS.includes(matcher.operator)) {
    return undefined;
  }
  try {
    new RegExp(matcher.value);
    return undefined;
  } catch {
    return t('alerting.silence-validation.regex-invalid', 'Invalid regular expression');
  }
}

/**
 * Finds matchers that duplicate an earlier one (same name, operator and value).
 * Rows with an empty name and value are ignored. Returns the indexes of the later duplicates.
 */
export function findDuplicateMatchers(matchers: MatcherFieldValue[]): number[] {
  const seen = new Set<string>();
  const duplicates: number[] = [];

  matchers.forEach((matcher, index) => {
    if (!matcher.name && !matcher.value) {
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

/** True when the duration is longer than 30 days. Unparseable durations are not long. */
export function isLongSilence(duration: string): boolean {
  const ms = durationToMilliseconds(duration.trim());
  return ms !== undefined && ms > LONG_SILENCE_MS;
}

/** Validates the comment: after trimming, it must be 3 to 1024 characters. */
export function validateComment(value: string): string | undefined {
  const length = value.trim().length;
  if (length < MIN_COMMENT_LENGTH) {
    return t('alerting.silence-validation.comment-too-short', 'Comment must be at least 3 characters');
  }
  if (length > MAX_COMMENT_LENGTH) {
    return t('alerting.silence-validation.comment-too-long', 'Comment must be at most 1024 characters');
  }
  return undefined;
}
