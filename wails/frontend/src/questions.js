// What the app asks before it does something that is hard to undo.
export const questions = {
  restart: () => ({
    title: 'Restart Syncthing?', action: 'Restart', does: ['syncthing.restart'],
    text: ['Syncing pauses for some seconds.'],
  }),
  shutdown: () => ({
    title: 'Shut Syncthing down?', action: 'Shut Down', does: ['syncthing.shutdown'],
    text: ['Nothing is synced until Syncthing is started again.',
      'This app cannot start it again; that takes the next login or a terminal.'],
  }),
  removeFolder: ({ id, label, path }) => ({
    title: `Remove ${label}?`, action: 'Remove Folder', does: ['folder.remove', { id }],
    text: ['Syncthing stops syncing this folder.', `The files stay in ${path}.`],
  }),
  removeDevice: ({ id, name }) => ({
    title: `Remove ${name}?`, action: 'Remove Device', does: ['device.remove', { id }],
    text: ['This device stops syncing with it.', 'Files on both devices stay.'],
  }),
  override: ({ id, label }) => ({
    title: `Override the changes in ${label}?`, action: 'Override Changes', does: ['folder.override', { id }],
    text: ['The folder on the other devices will be overwritten to become identical with this device.',
      'Files that are not here will be deleted on the other devices.'],
  }),
  revert: ({ id, label }) => ({
    title: `Revert the local changes in ${label}?`, action: 'Revert Local Changes', does: ['folder.revert', { id }],
    text: ['The folder on this device will be overwritten to become identical with the other devices.',
      'Files that were added here will be deleted.'],
  }),
  ignore: ({ kind, deviceID, deviceName, folderID, label }) => (kind === 'device' ? {
    title: `Ignore ${deviceName}?`, safe: 'Keep Request', action: 'Ignore Device',
    does: ['request.ignore', { deviceID, name: deviceName }],
    text: ['The device is not added, and Syncthing will not ask again.', 'The Web UI can undo it, in its settings.'],
  } : {
    title: `Ignore ${label}?`, safe: 'Keep Request', action: 'Ignore Folder',
    does: ['request.ignore', { deviceID, id: folderID, name: label }],
    text: [`The folder is not added, and Syncthing will not ask again if ${deviceName} offers it.`,
      'The Web UI can undo it, in its settings.'],
  }),
  restoreCopy: ({ folder, path, copy, done }) => ({
    title: 'Rename the copy back?', action: 'Rename Copy', does: ['conflict.restore', { id: folder, path: copy.path }, done],
    text: ['The copy keeps its content and gets the original name. Other copies stay.', copy.path, path],
  }),
};
