import { useState } from "react";
import { useAuth } from "../../contexts/AuthContext";
import toast from "react-hot-toast";
import { validateLoginFields } from "../../utils/formValidation";

function LoginForm() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");

  const { login, loading } = useAuth();

  const submit = async (e) => {
    e.preventDefault();
    const validationError = validateLoginFields({ username, password });
    if (validationError) {
      toast.error(validationError);
      return;
    }
    const loginError = await login(username.trim(), password);
    if (loginError) toast.error(loginError);
  };

  return (
    <>
      <form onSubmit={submit} noValidate>
        <fieldset className="fieldset bg-base-200 border-base-300 rounded-box w-full border p-4">
          <legend className="fieldset-legend w-full">Login</legend>

          <label className="label w-full">Username</label>
          <input
            type="text"
            value={username}
            className="input w-full"
            onChange={(e) => {
              setUsername(e.target.value);
            }}
            placeholder="your username..."
          />

          <label className="label w-full">Password</label>
          <input
            type="password"
            value={password}
            className="input w-full"
            onChange={(e) => {
              setPassword(e.target.value);
            }}
            placeholder="your password..."
          />
          <button className="btn btn-neutral w-full" disabled={loading} type="submit">
            {loading ? <span className="loading loading-spinner"></span> : "Login"}
          </button>
        </fieldset>
      </form>
    </>
  );
}

export default LoginForm;
