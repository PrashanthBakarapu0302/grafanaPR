import { useCallback, useEffect, useRef, useState } from 'react';
import { useAsyncFn, useDebounce } from 'react-use';

import { type SelectableValue } from '@grafana/data';
import { Trans, t } from '@grafana/i18n';
import { config } from '@grafana/runtime';
import { FlagKeys, getFeatureFlagClient } from '@grafana/runtime/internal';
import {
  Alert,
  Box,
  Button,
  ConfirmModal,
  EmptyState,
  Input,
  ScrollContainer,
  Select,
  Stack,
  TextLink,
} from '@grafana/ui';
import {
  getDashboardSnapshotSrv,
  type Snapshot,
  type SnapshotListOptions,
  type SnapshotListPage,
  type SnapshotSort,
} from 'app/features/dashboard/services/SnapshotSrv';

import { SnapshotListTableRow } from './SnapshotListTableRow';

const SEARCH_DEBOUNCE_MS = 300;

function getSortOptions(): Array<SelectableValue<SnapshotSort>> {
  return [
    { label: t('snapshot.sort.newest', 'Newest'), value: 'created-desc' },
    { label: t('snapshot.sort.oldest', 'Oldest'), value: 'created-asc' },
    { label: t('snapshot.sort.name-asc', 'Name A-Z'), value: 'name-asc' },
    { label: t('snapshot.sort.name-desc', 'Name Z-A'), value: 'name-desc' },
    { label: t('snapshot.sort.expires-soonest', 'Expires soonest'), value: 'expires-asc' },
  ];
}

export async function getSnapshots(opts?: SnapshotListOptions): Promise<SnapshotListPage> {
  const page = await getDashboardSnapshotSrv().getSnapshots(opts);
  return {
    items: page.items.map((snapshot) => ({
      ...snapshot,
      url: `${config.appUrl}dashboard/snapshot/${snapshot.key}`,
    })),
    continueToken: page.continueToken,
  };
}

export const SnapshotListTable = () => {
  const [snapshots, setSnapshots] = useState<Snapshot[]>([]);
  const [continueToken, setContinueToken] = useState<string | undefined>();
  const [removeSnapshot, setRemoveSnapshot] = useState<Snapshot | undefined>();
  const [searchText, setSearchText] = useState('');
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState<SnapshotSort | undefined>();
  const showControls = !getFeatureFlagClient().getBooleanValue(FlagKeys.SnapshotsKubernetesSnapshots, false);

  useDebounce(() => setQuery(searchText.trim()), SEARCH_DEBOUNCE_MS, [searchText]);

  // Each reset gets a new id; a response that finishes after a newer reset is dropped.
  const resetId = useRef(0);

  const [{ loading, error }, loadSnapshots] = useAsyncFn(
    async (token?: string) => {
      const id = resetId.current;
      const opts: SnapshotListOptions = token ? { continue: token } : {};
      if (showControls) {
        opts.query = query || undefined;
        opts.sort = sort;
      }
      const page = await getSnapshots(opts);
      if (id !== resetId.current) {
        return;
      }
      setSnapshots((prev) => (token ? [...prev, ...page.items] : page.items));
      setContinueToken(page.continueToken);
    },
    [query, sort, showControls],
    { loading: true }
  );

  // Changing the search or the sort starts again from page 1 with the new options.
  useEffect(() => {
    resetId.current += 1;
    setSnapshots([]);
    setContinueToken(undefined);
    loadSnapshots();
  }, [loadSnapshots]);

  const isInitialLoading = loading && snapshots.length === 0;
  const isLoadingMore = loading && snapshots.length > 0;

  const doRemoveSnapshot = useCallback(
    async (snapshot: Snapshot) => {
      const filteredSnapshots = snapshots.filter((ss) => ss.key !== snapshot.key);
      setSnapshots(filteredSnapshots);
      await getDashboardSnapshotSrv()
        .deleteSnapshot(snapshot.key)
        .catch(() => {
          setSnapshots(snapshots);
        });
    },
    [snapshots]
  );

  if (error && snapshots.length === 0 && !continueToken) {
    return (
      <Alert
        severity="error"
        title={t('snapshot.load-error.title', 'Failed to load snapshots')}
        action={
          <Button variant="secondary" onClick={() => loadSnapshots()}>
            <Trans i18nKey="snapshot.load-error.retry">Retry</Trans>
          </Button>
        }
      >
        {error.message}
      </Alert>
    );
  }

  const isSearching = showControls && query !== '';

  if (!isInitialLoading && snapshots.length === 0 && !continueToken) {
    // The controls stay visible here so a search or sort can always be changed back.
    const controls = showControls && (
      <SnapshotListControls
        searchText={searchText}
        onSearchChange={setSearchText}
        sort={sort}
        onSortChange={setSort}
      />
    );
    if (isSearching) {
      return (
        <>
          {controls}
          <EmptyState variant="not-found" message={t('snapshot.no-match.message', 'No snapshots match your search')} />
        </>
      );
    }
    return (
      <>
        {controls}
        <EmptyState
          variant="call-to-action"
          message={t('snapshot.empty-state.message', "You haven't created any snapshots yet")}
        >
          <Trans i18nKey="snapshot.empty-state.more-info">
            You can create a snapshot of any dashboard through the <b>Share</b> modal.{' '}
            <TextLink
              external
              href="https://grafana.com/docs/grafana/latest/visualizations/dashboards/share-dashboards-panels/#share-a-snapshot"
            >
              Learn more
            </TextLink>
          </Trans>
        </EmptyState>
      </>
    );
  }

  return (
    <ScrollContainer overflowY="visible" overflowX="auto" width="100%">
      {showControls && (
        <SnapshotListControls
          searchText={searchText}
          onSearchChange={setSearchText}
          sort={sort}
          onSortChange={setSort}
        />
      )}
      <table className="filter-table">
        <thead>
          <tr>
            <th>
              <strong>
                <Trans i18nKey="snapshot.name-column-header">Name</Trans>
              </strong>
            </th>
            <th>
              <strong>
                <Trans i18nKey="snapshot.url-column-header">Snapshot url</Trans>
              </strong>
            </th>
            <th style={{ width: '70px' }}></th>
            <th style={{ width: '30px' }}></th>
            <th style={{ width: '25px' }}></th>
          </tr>
        </thead>
        <tbody>
          {isInitialLoading ? (
            <>
              <SnapshotListTableRow.Skeleton />
              <SnapshotListTableRow.Skeleton />
              <SnapshotListTableRow.Skeleton />
            </>
          ) : (
            snapshots.map((snapshot) => (
              <SnapshotListTableRow
                key={snapshot.key}
                snapshot={snapshot}
                onRemove={() => setRemoveSnapshot(snapshot)}
              />
            ))
          )}
        </tbody>
      </table>

      {!isInitialLoading && continueToken && (
        <Box paddingTop={2}>
          <LoadMoreButton onClick={() => loadSnapshots(continueToken)} loading={isLoadingMore} />
        </Box>
      )}

      <ConfirmModal
        isOpen={!!removeSnapshot}
        title={t('manage-dashboards.snapshot-list-table.title-delete', 'Delete')}
        body={t(
          'manage-dashboards.snapshot-list-table.body-delete',
          "Are you sure you want to delete '{{snapshotToRemove}}'?",
          { snapshotToRemove: removeSnapshot?.name }
        )}
        confirmText={t('manage-dashboards.snapshot-list-table.confirmText-delete', 'Delete')}
        onDismiss={() => setRemoveSnapshot(undefined)}
        onConfirm={() => {
          doRemoveSnapshot(removeSnapshot!);
          setRemoveSnapshot(undefined);
        }}
      />
    </ScrollContainer>
  );
};

interface SnapshotListControlsProps {
  searchText: string;
  onSearchChange: (value: string) => void;
  sort: SnapshotSort | undefined;
  onSortChange: (value: SnapshotSort | undefined) => void;
}

function SnapshotListControls({ searchText, onSearchChange, sort, onSortChange }: SnapshotListControlsProps) {
  return (
    <Stack direction="row" gap={2} alignItems="center" wrap="wrap">
      <Input
        type="search"
        width={40}
        value={searchText}
        placeholder={t('snapshot.search.placeholder', 'Search snapshots')}
        aria-label={t('snapshot.search.label', 'Search snapshots')}
        onChange={(e) => onSearchChange(e.currentTarget.value)}
      />
      <Select
        width={28}
        aria-label={t('snapshot.sort.label', 'Sort snapshots')}
        options={getSortOptions()}
        value={sort}
        placeholder={t('snapshot.sort.placeholder', 'Newest')}
        onChange={(option) => onSortChange(option?.value)}
      />
    </Stack>
  );
}

interface LoadMoreButtonProps {
  onClick: () => void;
  loading: boolean;
}

function LoadMoreButton({ onClick, loading }: LoadMoreButtonProps) {
  return (
    <Button type="button" variant="secondary" onClick={onClick} disabled={loading}>
      {loading ? (
        <Trans i18nKey="snapshot.load-more.loading">Loading more snapshots…</Trans>
      ) : (
        <Trans i18nKey="snapshot.load-more.label">Show more snapshots</Trans>
      )}
    </Button>
  );
}
