const emailPattern = /^[^\s@]+@[^\s@]+$/u;
const pdfSignature = new TextEncoder().encode("%PDF-");
const maxUploadBytes = 10 * 1024 * 1024;

function characterCount(value) {
  return Array.from(value).length;
}

function utf8ByteLength(value) {
  return new TextEncoder().encode(value).length;
}

function hasControlCharacters(value) {
  return Array.from(value).some((character) => {
    const codePoint = character.codePointAt(0);
    return codePoint <= 0x1f || (codePoint >= 0x7f && codePoint <= 0x9f);
  });
}

export function validateUsername(value) {
  const username = value.trim();
  const length = characterCount(username);
  if (length < 3 || length > 64 || hasControlCharacters(username)) {
    return "Username must be between 3 and 64 characters.";
  }
  return "";
}

export function validateEmail(value) {
  const email = value.trim();
  if (
    email.length === 0 ||
    utf8ByteLength(email) > 254 ||
    /[\r\n]/u.test(email) ||
    !emailPattern.test(email)
  ) {
    return "Enter a valid email address (maximum 254 characters).";
  }
  return "";
}

export function validateRegistrationFields({ username, email, password }) {
  const usernameError = validateUsername(username);
  if (usernameError) return usernameError;

  const emailError = validateEmail(email);
  if (emailError) return emailError;

  const passwordLength = utf8ByteLength(password);
  if (passwordLength < 8 || passwordLength > 72) {
    return "Password must be between 8 and 72 bytes.";
  }
  return "";
}

export function validateLoginFields({ username, password }) {
  const normalizedUsername = username.trim();
  if (
    !normalizedUsername ||
    characterCount(normalizedUsername) > 64 ||
    hasControlCharacters(normalizedUsername)
  ) {
    return "Enter a valid username (maximum 64 characters).";
  }
  if (!password || utf8ByteLength(password) > 72) {
    return "Enter a password of at most 72 bytes.";
  }
  return "";
}

export function validateCompanyFields({ name, website, description }) {
  const companyName = name.trim();
  if (!companyName || characterCount(companyName) > 160) {
    return "Company name is required and must be at most 160 characters.";
  }
  if (characterCount(description.trim()) > 5000) {
    return "Company description must be at most 5000 characters.";
  }

  const companyWebsite = website.trim();
  if (companyWebsite) {
    if (/\s/u.test(companyWebsite) || hasControlCharacters(companyWebsite)) {
      return "Company website must be an HTTP or HTTPS URL.";
    }
    try {
      const parsed = new URL(companyWebsite);
      if (
        !["http:", "https:"].includes(parsed.protocol) ||
        !parsed.hostname ||
        parsed.username ||
        parsed.password
      ) {
        return "Company website must be an HTTP or HTTPS URL without credentials.";
      }
    } catch {
      return "Company website must be an HTTP or HTTPS URL.";
    }
  }
  return "";
}

export async function validatePDFFile(file, fieldName) {
  if (!file || file.size === 0) {
    return `${fieldName} PDF is required and cannot be empty.`;
  }
  if (file.size > maxUploadBytes) {
    return `${fieldName} must be no larger than 10 MiB.`;
  }

  try {
    const header = new Uint8Array(await file.slice(0, 1024).arrayBuffer());
    const hasPDFSignature = header.some((_, start) =>
      start + pdfSignature.length <= header.length &&
      pdfSignature.every((byte, offset) => header[start + offset] === byte)
    );
    return hasPDFSignature ? "" : `${fieldName} must be a PDF file.`;
  } catch {
    return `Could not read the ${fieldName.toLowerCase()} file.`;
  }
}

export function validateJobFields({ companyName, title, description, languages }) {
  const normalizedCompanyName = companyName.trim();
  if (!normalizedCompanyName || characterCount(normalizedCompanyName) > 160) {
    return "Company name is required and must be at most 160 characters.";
  }

  const normalizedTitle = title.trim();
  if (!normalizedTitle || characterCount(normalizedTitle) > 200) {
    return "Job title is required and must be at most 200 characters.";
  }

  const normalizedDescription = description.trim();
  if (!normalizedDescription || characterCount(normalizedDescription) > 20000) {
    return "Job description is required and must be at most 20000 characters.";
  }

  if (languages.length > 30) {
    return "You can add at most 30 required skills.";
  }
  if (languages.some((language) => {
    const normalizedLanguage = language.trim();
    const length = characterCount(normalizedLanguage);
    return length < 1 || length > 64;
  })) {
    return "Each required skill must be between 1 and 64 characters.";
  }
  return "";
}
