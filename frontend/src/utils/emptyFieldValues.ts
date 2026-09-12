/**
 * Text-like field types backed by nullable char/text columns. The Odoo web
 * client never submits "" for an empty text widget: an untouched or cleared
 * field is left out on create or sent as False on update, so the column stays
 * NULL and reads back as False. Submitting "" instead stores a real empty
 * string that reads back as "". Forms map an empty value of these types to
 * null so the ORM stores NULL (and clears an existing value on update), while
 * a user who actually types something still round-trips the string.
 */
export const NULL_WHEN_EMPTY_FIELD_TYPES = new Set([
  'text',
  'textarea',
  'email',
  'password',
  'tel',
  'url',
]);
