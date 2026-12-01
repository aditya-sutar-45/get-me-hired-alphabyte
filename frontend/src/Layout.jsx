import { Outlet } from "react-router-dom";
import Navbar from "./components/General/Navbar";
import { Toaster } from "react-hot-toast";

function Layout() {
  return (
    <>
      <Toaster position="top-right" />
      <Navbar />
      <main className="w-dvw pt-[5vh]">
        <Outlet />
      </main>
    </>
  );
}

export default Layout;
