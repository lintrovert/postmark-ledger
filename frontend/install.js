const mailEnabled = document.getElementById('mailEnabled');
if (mailEnabled) {
  const transport = document.getElementById('mailTransport');
  const auth = document.getElementById('smtpAuth');
  function updateMailFields() {
    document.getElementById('mailFields').disabled = !mailEnabled.checked;
    document.getElementById('smtpFields').disabled = transport.value !== 'smtp';
    document.getElementById('smtpFields').hidden = transport.value !== 'smtp';
    document.getElementById('smtpCredentials').disabled = !auth.checked;
  }
  [mailEnabled, transport, auth].forEach(control => control.addEventListener('change', updateMailFields));
  updateMailFields();
}
