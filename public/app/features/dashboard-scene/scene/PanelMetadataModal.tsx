import { useId, useState } from 'react';

import { t, Trans } from '@grafana/i18n';
import {
  type SceneComponentProps,
  SceneObjectBase,
  type SceneObjectRef,
  type SceneObjectState,
  type VizPanel,
} from '@grafana/scenes';
import { Button, Field, Input, Modal, Stack, TextArea } from '@grafana/ui';

import { changePanelMetadata } from '../actions/panel/changePanelMetadata';
import { type ModalSceneObjectLike } from '../sharing/types';
import { getDashboardSceneFor } from '../utils/utils';

export const PANEL_TITLE_MAX_LENGTH = 120;
export const PANEL_DESCRIPTION_MAX_LENGTH = 500;

interface PanelMetadataModalState extends SceneObjectState {
  panelRef: SceneObjectRef<VizPanel>;
}

export class PanelMetadataModal extends SceneObjectBase<PanelMetadataModalState> implements ModalSceneObjectLike {
  static Component = PanelMetadataModalRenderer;

  public onDismiss = () => {
    getDashboardSceneFor(this).closeModal();
  };

  public onSave = (title: string, description: string) => {
    const panel = this.state.panelRef.resolve();
    changePanelMetadata(panel, {
      title: title.trim(),
      description: description || undefined,
    });
    this.onDismiss();
  };
}

function PanelMetadataModalRenderer({ model }: SceneComponentProps<PanelMetadataModal>) {
  const panel = model.state.panelRef.resolve();
  const { title: initialTitle, description: initialDescription } = panel.useState();
  const [title, setTitle] = useState(initialTitle ?? '');
  const [description, setDescription] = useState(initialDescription ?? '');
  const titleId = useId();
  const descriptionId = useId();

  const trimmedTitle = title.trim();
  const titleError = getTitleError(trimmedTitle);
  const descriptionError = description.length > PANEL_DESCRIPTION_MAX_LENGTH;
  const isUnchanged = trimmedTitle === (initialTitle ?? '') && description === (initialDescription ?? '');
  const canSave = !titleError && !descriptionError && !isUnchanged;

  return (
    <Modal
      isOpen={true}
      title={t('dashboard.panel-metadata-modal.title', 'Edit title and description')}
      onDismiss={model.onDismiss}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (canSave) {
            model.onSave(title, description);
          }
        }}
      >
        <Stack direction="column" gap={2}>
          <Field
            noMargin
            label={t('dashboard.panel-metadata-modal.title-label', 'Title')}
            htmlFor={titleId}
            invalid={Boolean(titleError)}
            error={titleError}
            required
          >
            <Input
              id={titleId}
              value={title}
              autoFocus
              maxLength={PANEL_TITLE_MAX_LENGTH + 1}
              onChange={(event) => setTitle(event.currentTarget.value)}
            />
          </Field>
          <Field
            noMargin
            label={t('dashboard.panel-metadata-modal.description-label', 'Description')}
            htmlFor={descriptionId}
            invalid={descriptionError}
            error={
              descriptionError
                ? t(
                    'dashboard.panel-metadata-modal.description-too-long',
                    'Description must be 500 characters or fewer'
                  )
                : undefined
            }
          >
            <TextArea
              id={descriptionId}
              value={description}
              rows={4}
              onChange={(event) => setDescription(event.currentTarget.value)}
            />
          </Field>
          <div>
            {description.length}/{PANEL_DESCRIPTION_MAX_LENGTH}
          </div>
          <Modal.ButtonRow>
            <Button variant="secondary" fill="outline" onClick={model.onDismiss}>
              <Trans i18nKey="dashboard.panel-metadata-modal.cancel">Cancel</Trans>
            </Button>
            <Button type="submit" disabled={!canSave}>
              <Trans i18nKey="dashboard.panel-metadata-modal.save">Save</Trans>
            </Button>
          </Modal.ButtonRow>
        </Stack>
      </form>
    </Modal>
  );
}

function getTitleError(trimmedTitle: string): string | undefined {
  if (!trimmedTitle) {
    return t('dashboard.panel-metadata-modal.title-required', 'Title is required');
  }
  if (trimmedTitle.length > PANEL_TITLE_MAX_LENGTH) {
    return t('dashboard.panel-metadata-modal.title-too-long', 'Title must be 120 characters or fewer');
  }
  return undefined;
}
