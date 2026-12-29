import { t } from './i18n.js';

// What the app asks before it does something that is hard to undo.
export const questions = {
  restart: () => ({
    title: t('Restart Syncthing?'), action: 'Restart', does: ['syncthing.restart'],
    text: [t('Syncing pauses for some seconds.')],
  }),
  shutdown: () => ({
    title: t('Shut Syncthing down?'), action: 'Shut Down', does: ['syncthing.shutdown'],
    text: [t('Nothing is synced until Syncthing is started again.'),
      t('This app cannot start it again; that takes the next login or a terminal.')],
  }),
  removeFolder: ({ id, label, path }) => ({
    title: t('Remove {name}?', { name: label }), action: 'Remove Folder', does: ['folder.remove', { id, path }],
    text: [t('Syncthing stops syncing this folder.'), t('The files stay in {path}.', { path })],
  }),
  removeDevice: ({ id, name }) => ({
    title: t('Remove {name}?', { name }), action: 'Remove Device', does: ['device.remove', { id }],
    text: [t('This device stops syncing with it.'), t('Files on both devices stay.')],
  }),
  override: ({ id, label, path, type }) => ({
    title: t('Override the changes in {name}?', { name: label }), action: 'Override Changes', does: ['folder.override', { id, path, type }],
    text: [t('The folder on the other devices will be overwritten to become identical with this device.'),
      t('Files that are not here will be deleted on the other devices.')],
  }),
  revert: ({ id, label, path, type }) => ({
    title: t('Revert the local changes in {name}?', { name: label }), action: 'Revert Local Changes', does: ['folder.revert', { id, path, type }],
    text: [t('The folder on this device will be overwritten to become identical with the other devices.'),
      t('Files that were added here will be deleted.')],
  }),
  unexpected: ({ id, label, path, type }) => ({
    title: t('Delete what does not belong in {name}?', { name: label }), action: 'Delete Unexpected Items', does: ['folder.revert', { id, path, type }],
    text: [t('Only encrypted data of other devices belongs in this folder. Everything else in it will be deleted.')],
  }),
  ignore: ({ kind, deviceID, deviceName, folderID, label }) => (kind === 'device' ? {
    title: t('Ignore {name}?', { name: deviceName }), safe: 'Keep Request', action: 'Ignore Device',
    does: ['request.ignore', { deviceID, name: deviceName }],
    text: [t('The device is not added, and Syncthing will not ask again.'), t('The Web UI can undo it, in its settings.')],
  } : {
    title: t('Ignore {name}?', { name: label }), safe: 'Keep Request', action: 'Ignore Folder',
    does: ['request.ignore', { deviceID, id: folderID, name: label }],
    text: [t('The folder is not added, and Syncthing will not ask again if {name} offers it.', { name: deviceName }),
      t('The Web UI can undo it, in its settings.')],
  }),
  restoreCopy: ({ folder, path, copy, done }) => ({
    title: t('Rename the copy back?'), action: 'Rename Copy', does: ['conflict.restore', { id: folder, path: copy.path }, done],
    text: [t('The copy keeps its content and gets the original name. Other copies stay.'), copy.path, path],
  }),
};
