import { createContext, useContext, useEffect, useState } from "react";
import { BACKEND_BASE_URL } from "../constants";
import toast from "react-hot-toast";

const AuthContext = createContext();

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null);
  // The stored session is checked after mount; begin in a loading state so
  // routes do not treat the initial null user as a logged-out result.
  const [loading, setLoading] = useState(true);
  const [authError, setAuthError] = useState("");

  const BASE_URL = BACKEND_BASE_URL

  async function fetchUser() {
    setAuthError("");
    setLoading(true);
    try {
      const response = await fetch(`${BASE_URL}/user`, {
        method: "GET",
        credentials: "include",
      });

      if (response.status === 401) {
        setUser(null);
        return null;
      }

      if (!response.ok) throw new Error("failed to fetch user");

      const data = await response.json();
      setUser(data);
      return data;
    } catch (err) {
      setUser(null);
      return null;
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    fetchUser();
  }, []);

  async function register(username, email, password, resume) {
    setLoading(true);
    setAuthError("");
    try {
      const formData = new FormData();

      formData.append("username", username);
      formData.append("email", email);
      formData.append("password", password);
      formData.append("resume", resume);
      formData.append("role", "user")

      const res = await fetch(`${BASE_URL}/users`, {
        method: "POST",
        body: formData,
      });

      const data = await res.json();

      if (!res.ok) {
        const message = data.error || "failed to register";
        setAuthError(message);
        throw new Error(message);
      } else {
        const loginError = await login(username, password);
        if (loginError) {
          throw new Error("Account created, but automatic sign-in failed. Please log in manually.");
        }
      }

      return data;
    } catch (err) {
      setAuthError(err.message || "something went wrong");
      console.error(err);
      throw err;
    } finally {
      setLoading(false);
    }
  }

  async function registerAsCompany(companyUsername, companyEmail, companyPassword, companyName, companyWebsite, companyDescription) {
    setLoading(true);
    setAuthError("");
    try {
      const formData = new FormData();

      formData.append("username", companyUsername);
      formData.append("email", companyEmail);
      formData.append("password", companyPassword);
      formData.append("company_name", companyName)
      formData.append("company_website", companyWebsite);
      formData.append("company_description", companyDescription);
      formData.append("role", "company")

      const res = await fetch(`${BASE_URL}/users`, {
        method: "POST",
        body: formData,
      });

      const data = await res.json();

      if (!res.ok) {
        const message = data.error || "failed to register";
        setAuthError(message);
        throw new Error(message);
      } else {
        toast.success("Registered as a company.");
      }

      return data;
    } catch (err) {
      setAuthError(err.message || "something went wrong");
      console.error(err);
      throw err;
    } finally {
      setLoading(false);
    }
  }

  async function login(username, password) {
    setLoading(true);
    setAuthError("");
    try {
      const res = await fetch(`${BASE_URL}/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "include",
        body: JSON.stringify({ username, password }),
      });

      const data = await res.json();

      if (res.ok) {
        const currentUser = await fetchUser();
        if (!currentUser) {
          const message = "Login succeeded, but the session could not be loaded. Please try logging in again.";
          setAuthError(message);
          return message;
        }
        return "";
      } else {
        const message = "Incorrect username or password.";
        setAuthError(message);
        return message;
      }
    } catch (err) {
      const message = "Something went wrong while logging in.";
      setAuthError(message);
      console.error(err);
      return message;
    } finally {
      setLoading(false);
    }
  }

  async function logout() {
    setAuthError("");
    setLoading(true);
    try {
      await fetch(`${BASE_URL}/logout`, {
        method: "GET",
        credentials: "include",
      });
      setUser(null);
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthContext.Provider
      value={{ user, register, registerAsCompany, login, logout, loading, authError }}
    >
      {children}
    </AuthContext.Provider>
  );
}
export function useAuth() {
  return useContext(AuthContext);
}
