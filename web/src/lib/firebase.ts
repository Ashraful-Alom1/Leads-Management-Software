"use client";

import { initializeApp, getApps } from "firebase/app";
import {
  connectAuthEmulator,
  createUserWithEmailAndPassword,
  getAuth,
  getRedirectResult,
  GoogleAuthProvider,
  sendEmailVerification,
  sendPasswordResetEmail,
  signInWithEmailAndPassword,
  signInWithPopup,
  signInWithRedirect,
  signOut,
} from "firebase/auth";

const firebaseConfig = {
  apiKey: process.env.NEXT_PUBLIC_FIREBASE_API_KEY || "demo-local-api-key",
  authDomain: process.env.NEXT_PUBLIC_FIREBASE_AUTH_DOMAIN || "leadpulse-local.firebaseapp.com",
  projectId: process.env.NEXT_PUBLIC_FIREBASE_PROJECT_ID || "leadpulse-local",
  storageBucket: process.env.NEXT_PUBLIC_FIREBASE_STORAGE_BUCKET,
  messagingSenderId: process.env.NEXT_PUBLIC_FIREBASE_MESSAGING_SENDER_ID,
  appId: process.env.NEXT_PUBLIC_FIREBASE_APP_ID,
  measurementId: process.env.NEXT_PUBLIC_FIREBASE_MEASUREMENT_ID,
};

let emulatorConnected = false;

export function getFirebaseAuth() {
  const app = getApps().length ? getApps()[0] : initializeApp(firebaseConfig);
  const auth = getAuth(app);
  const emulatorHost = process.env.NEXT_PUBLIC_FIREBASE_AUTH_EMULATOR_HOST;
  if (!emulatorConnected && emulatorHost) {
    try {
      connectAuthEmulator(auth, emulatorHost, { disableWarnings: true });
      emulatorConnected = true;
    } catch {
      // Ignore if already connected during HMR
    }
  }
  return auth;
}

export async function loginWithEmail(email: string, password: string) {
  const auth = getFirebaseAuth();
  return signInWithEmailAndPassword(auth, email.trim(), password);
}

export async function registerWithEmail(email: string, password: string) {
  const auth = getFirebaseAuth();
  const cred = await createUserWithEmailAndPassword(auth, email.trim(), password);
  try {
    await sendEmailVerification(cred.user);
  } catch {
    // non-fatal
  }
  return cred;
}

export async function resetPassword(email: string) {
  const auth = getFirebaseAuth();
  return sendPasswordResetEmail(auth, email.trim());
}

export async function loginWithGoogle() {
  const auth = getFirebaseAuth();
  const provider = new GoogleAuthProvider();
  provider.setCustomParameters({ prompt: "select_account" });
  try {
    return await signInWithPopup(auth, provider);
  } catch (err: unknown) {
    const code = (err as { code?: string })?.code;
    if (code === "auth/popup-blocked") {
      await signInWithRedirect(auth, provider);
      return null;
    }
    throw err;
  }
}

export async function completeGoogleRedirect() {
  const auth = getFirebaseAuth();
  return getRedirectResult(auth);
}

export async function logoutFirebase() {
  const auth = getFirebaseAuth();
  return signOut(auth);
}

export async function getIdToken(): Promise<string | null> {
  const auth = getFirebaseAuth();
  const user = auth.currentUser;
  if (!user) return null;
  return user.getIdToken();
}

export function formatFirebaseAuthError(err: unknown): string {
  const code = (err as { code?: string })?.code || "";
  const msg = err instanceof Error ? err.message : "Authentication failed.";
  if (typeof console !== "undefined") {
    console.warn("[LeadPulse Auth]", code || "no-code", msg);
  }
  switch (code) {
    case "auth/operation-not-allowed":
      return "Google or Email/Password sign-in is disabled in Firebase Console → Authentication → Sign-in method.";
    case "auth/unauthorized-domain": {
      const host = typeof window !== "undefined" ? window.location.hostname : "localhost";
      if (host !== "localhost") {
        return `Domain "${host}" is not authorized in Firebase. Open http://localhost:3000/login instead (or add "${host}" in Firebase Console → Authentication → Settings → Authorized domains).`;
      }
      return `Domain "${host}" is not in Firebase Console → Authentication → Settings → Authorized domains.`;
    }
    case "auth/popup-closed-by-user":
      return "Google sign-in popup was closed before finishing. Try again and complete the Google consent screen.";
    case "auth/cancelled-popup-request":
      return "Another sign-in popup is already open. Complete or close it first.";
    case "auth/account-exists-with-different-credential":
      return "An account already exists with this email using another sign-in method (Email/Password). Sign in with password or reset it.";
    case "auth/network-request-failed":
      return "Network error reaching Firebase Auth servers. Check internet/firewall/ad-blocker.";
    case "auth/invalid-credential":
    case "auth/wrong-password":
    case "auth/user-not-found":
      return "Invalid email or password. Use 'Reset Password' or 'Set Password' if you haven't created a password yet.";
    case "auth/email-already-in-use":
      return "This email already has a Firebase account. Sign in above or click 'Reset Password'.";
    case "auth/weak-password":
      return "Password must be at least 6 characters.";
    case "auth/too-many-requests":
      return "Too many attempts. Please wait a minute and try again.";
    default:
      return msg;
  }
}
