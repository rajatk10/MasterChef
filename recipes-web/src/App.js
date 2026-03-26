import React, { useState, useEffect } from 'react';
import './App.css';

const API_BASE_URL = (process.env.REACT_APP_API_BASE_URL).replace(/\/$/, '');
const TOKEN_KEY = 'accessToken';

function App() {
    const [recipes, setRecipes] = useState([]);
    const [accessToken, setAccessToken] = useState(() => localStorage.getItem(TOKEN_KEY) || '');

    const [authMode, setAuthMode] = useState("signin");
    const [authForm, setAuthForm] = useState({ username: "", password: "", email: "" });
    const [authError, setAuthError] = useState("");
    const [authMessage, setAuthMessage] = useState("");

    const [createForm, setCreateForm] = useState({
        name: "",
        tags: "",
        ingredients: "",
        instructions: "",
        imageUrl: "",
    });
    const [createError, setCreateError] = useState("");
    const [createMessage, setCreateMessage] = useState("");

    const [searchText, setSearchText] = useState("");
    const [searchResults, setSearchResults] = useState([]);
    const [searchedRecipe, setSearchedRecipe] = useState(null);
    const [searchError, setSearchError] = useState("");
    const [isSearching, setIsSearching] = useState(false);
    const [isLoadingDetail, setIsLoadingDetail] = useState(false);

    useEffect(() => {
        fetch(`${API_BASE_URL}/recipes`)
            .then(res => {
                if (!res.ok) throw new Error(`Failed to fetch recipes: ${res.status}`);
                return res.json();
            })
            .then(data => {
                setRecipes(Array.isArray(data) ? data : []);
            })
            .catch(err => {
                console.error("Error fetching recipes:", err);
                setRecipes([]);
            });
    }, []);

    const handleSearch = async () => {
        const query = searchText.trim();
        if (!query) return;

        setIsSearching(true);
        setSearchError("");
        setSearchedRecipe(null);

        try {
            const response = await fetch(`${API_BASE_URL}/recipes/search?q=${encodeURIComponent(query)}`);
            if (!response.ok) {
                throw new Error("Search failed");
            }

            const data = await response.json();
            const results = Array.isArray(data) ? data : [];
            setSearchResults(results);
            if (results.length === 0) {
                setSearchError("No recipes found for this search.");
            }
        } catch (err) {
            setSearchError(err.message || "Search failed");
            setSearchResults([]);
        } finally {
            setIsSearching(false);
        }
    };

    const handleRecipeIdClick = async (id) => {
        setIsLoadingDetail(true);
        setSearchError("");

        try {
            const response = await fetch(`${API_BASE_URL}/recipe/${id}`);
            if (!response.ok) {
                throw new Error("Recipe not found");
            }

            const data = await response.json();
            setSearchedRecipe(data);
        } catch (err) {
            setSearchError(err.message || "Failed to fetch recipe details");
            setSearchedRecipe(null);
        } finally {
            setIsLoadingDetail(false);
        }
    };

    const clearSearch = () => {
        setSearchText("");
        setSearchResults([]);
        setSearchedRecipe(null);
        setSearchError("");
    };

    const toList = (value) => value.split(",").map((v) => v.trim()).filter(Boolean);

    const handleAuthFieldChange = (field, value) => {
        setAuthForm((prev) => ({ ...prev, [field]: value }));
    };

    const handleCreateFieldChange = (field, value) => {
        setCreateForm((prev) => ({ ...prev, [field]: value }));
    };

    const fetchRecipes = async () => {
        try {
            const res = await fetch(`${API_BASE_URL}/recipes`);
            const data = await res.json();
            setRecipes(Array.isArray(data) ? data : []);
        } catch (err) {
            console.error("[FETCH_RECIPES_FAILED]", err);
        }
    };

    const handleSignIn = async (e) => {
        e.preventDefault();
        setAuthError("");
        setAuthMessage("");
        try {
            const payload = {
                username: authForm.username,
                password: authForm.password,
            };

            const response = await fetch(`${API_BASE_URL}/signin`, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify(payload),
            });

            const data = await response.json();

            if (!response.ok) {
                console.error("[SIGNIN_FAILED]", { status: response.status, response: data });
                throw new Error(data.error || "Sign in failed");
            }

            if (!data.accessToken) {
                console.error("[SIGNIN_FAILED_MISSING_TOKEN]", data);
                throw new Error("accessToken missing in /signin response");
            }

            localStorage.setItem(TOKEN_KEY, data.accessToken);
            setAccessToken(data.accessToken);
            setAuthMessage("Signed in successfully");
            setAuthForm((prev) => ({ ...prev, password: "" }));
        } catch (err) {
            console.error("[SIGNIN_EXCEPTION]", err);
            setAuthError(err.message || "Sign in failed");
        }
    };

    const handleSignUp = async (e) => {
        e.preventDefault();
        setAuthError("");
        setAuthMessage("");
        try {
            const payload = {
                username: authForm.username,
                password: authForm.password,
                email: authForm.email,
            };

            const response = await fetch(`${API_BASE_URL}/signup`, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify(payload),
            });

            const data = await response.json();

            if (!response.ok) {
                console.error("[SIGNUP_FAILED]", { status: response.status, response: data });
                throw new Error(data.error || "Sign up failed");
            }

            setAuthMessage(data.message || "Signed up successfully. Please sign in.");
            setAuthMode("signin");
        } catch (err) {
            console.error("[SIGNUP_EXCEPTION]", err);
            setAuthError(err.message || "Sign up failed");
        }
    };

    const handleSignOut = () => {
        localStorage.removeItem(TOKEN_KEY);
        setAccessToken("");
        setAuthMessage("Signed out");
        setCreateMessage("");
    };

    const handleCreateRecipe = async (e) => {
        e.preventDefault();
        setCreateError("");
        setCreateMessage("");

        if (!accessToken) {
            const msg = "Please sign in first";
            console.error("[CREATE_RECIPE_BLOCKED_UNAUTH]", msg);
            setCreateError(msg);
            return;
        }

        try {
            const payload = {
                name: createForm.name,
                tags: toList(createForm.tags),
                ingredients: toList(createForm.ingredients),
                instructions: toList(createForm.instructions),
                imageUrl: createForm.imageUrl,
            };

            const response = await fetch(`${API_BASE_URL}/recipe`, {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                    Authorization: `Bearer ${accessToken}`,
                },
                body: JSON.stringify(payload),
            });

            const data = await response.json();

            if (!response.ok) {
                console.error("[CREATE_RECIPE_FAILED]", { status: response.status, response: data });
                throw new Error(data.error || "Failed to create recipe");
            }

            setCreateMessage("Recipe created successfully");
            setCreateForm({ name: "", tags: "", ingredients: "", instructions: "", imageUrl: "" });
            await fetchRecipes();
        } catch (err) {
            console.error("[CREATE_RECIPE_EXCEPTION]", err);
            setCreateError(err.message || "Failed to create recipe");
        }
    };

    const backToResults = () => {
        setSearchedRecipe(null);
    };

    const getRecipeImage = (id) => {
        return `https://picsum.photos/seed/${id}/400/300`;
    };

    return (
        <div className="App">
            <header>
                <h1>Welcome to MasterChef</h1>
            </header>

            <div className="app-layout">
                <main className="main-column">
                    <div className="search-container">
                        <input
                            className="search-input"
                            type="text"
                            value={searchText}
                            onChange={(e) => setSearchText(e.target.value)}
                            onKeyDown={(e) => e.key === "Enter" && handleSearch()}
                            placeholder="Search recipes by name or tag..."
                        />
                        <button className="btn btn-primary" onClick={handleSearch} disabled={isSearching}>
                            {isSearching ? "Searching..." : "Search"}
                        </button>
                        <button className="btn btn-secondary" onClick={clearSearch}>Clear</button>
                    </div>

                    <p className="search-hint">Try searches like: paneer, biryani, indian, vegetarian</p>

                    {searchError && <p className="error-message">{searchError}</p>}

                    {searchedRecipe ? (
                        <div>
                            <div className="results-actions">
                                <h2 className="section-title">Recipe Details</h2>
                                <button className="btn btn-primary" onClick={backToResults}>Back to Results</button>
                            </div>
                            <div className="recipe-grid" style={{ gridTemplateColumns: 'minmax(300px, 500px)' }}>
                                <div className="recipe-card">
                                    <img
                                        src={searchedRecipe.imageUrl ? `${API_BASE_URL}/${searchedRecipe.imageUrl}` : getRecipeImage(searchedRecipe.id)}
                                        alt={searchedRecipe.name}
                                        className="recipe-image"
                                    />
                                    <div className="recipe-content">
                                        <h3 className="recipe-title">{searchedRecipe.name}</h3>
                                        <p className="recipe-id">ID: {searchedRecipe.id}</p>
                                        <div className="recipe-details">
                                            <strong>Ingredients:</strong>
                                            {searchedRecipe.ingredients && searchedRecipe.ingredients.length > 0 ? (
                                                <ul style={{ paddingLeft: "20px", marginTop: "5px" }}>
                                                    {searchedRecipe.ingredients.map((ingredient, index) => (
                                                        <li key={index}>{ingredient}</li>
                                                    ))}
                                                </ul>
                                            ) : (
                                                <p>None</p>
                                            )}
                                        </div>

                                        <div className="recipe-details">
                                            <strong>Instructions:</strong>
                                            {searchedRecipe.instructions && searchedRecipe.instructions.length > 0 ? (
                                                <ol style={{ paddingLeft: "20px", marginTop: "5px" }}>
                                                    {searchedRecipe.instructions.map((instruction, index) => (
                                                        <li key={index}>{instruction}</li>
                                                    ))}
                                                </ol>
                                            ) : (
                                                <p>None</p>
                                            )}
                                        </div>
                                        <div className="recipe-tags">
                                            {searchedRecipe.tags ? searchedRecipe.tags.map(tag => (
                                                <span key={tag} className="tag">{tag}</span>
                                            )) : <span className="tag">No tags</span>}
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>
                    ) : searchResults.length > 0 ? (
                        <div>
                            <div className="results-actions">
                                <h2 className="section-title">Search Results</h2>
                                <span className="search-meta">{searchResults.length} recipe(s) found</span>
                            </div>
                            <div className="recipe-grid">
                                {searchResults.map((recipe) => (
                                    <div key={recipe.id} className="recipe-card">
                                        <img
                                            src={recipe.imageUrl ? `${API_BASE_URL}/${recipe.imageUrl}` : getRecipeImage(recipe.id)}
                                            alt={recipe.name}
                                            className="recipe-image"
                                        />
                                        <div className="recipe-content">
                                            <h3 className="recipe-title">{recipe.name}</h3>
                                            <p className="recipe-id">
                                                ID:{" "}
                                                <button
                                                    type="button"
                                                    className="recipe-id-link"
                                                    onClick={() => handleRecipeIdClick(recipe.id)}
                                                    disabled={isLoadingDetail}
                                                >
                                                    {recipe.id}
                                                </button>
                                            </p>
                                            <p className="recipe-details">Click the highlighted ID to open full recipe details.</p>
                                            <div className="recipe-tags">
                                                {recipe.tags ? recipe.tags.map(tag => (
                                                    <span key={tag} className="tag">{tag}</span>
                                                )) : <span className="tag">No tags</span>}
                                            </div>
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </div>
                    ) : (
                        <div>
                            <h2 className="section-title">All Recipes</h2>
                            <div className="recipe-grid">
                                {recipes && recipes.map((recipe) => (
                                    <div key={recipe.id} className="recipe-card">
                                        <img
                                            src={recipe.imageUrl ? `${API_BASE_URL}/${recipe.imageUrl}` : getRecipeImage(recipe.id)}
                                            alt={recipe.name}
                                            className="recipe-image"
                                        />
                                        <div className="recipe-content">
                                            <h3 className="recipe-title">{recipe.name}</h3>
                                            <p className="recipe-id">ID: {recipe.id}</p>
                                            <div className="recipe-details">
                                                <strong>Ingredients:</strong>
                                                {recipe.ingredients && recipe.ingredients.length > 0 ? (
                                                    <ul style={{ paddingLeft: "20px", marginTop: "5px" }}>
                                                        {recipe.ingredients.map((ingredient, index) => (
                                                            <li key={index}>{ingredient}</li>
                                                        ))}
                                                    </ul>
                                                ) : (
                                                    <p>None</p>
                                                )}
                                            </div>

                                            <div className="recipe-details">
                                                <strong>Instructions:</strong>
                                                {recipe.instructions && recipe.instructions.length > 0 ? (
                                                    <ol style={{ paddingLeft: "20px", marginTop: "5px" }}>
                                                        {recipe.instructions.map((instruction, index) => (
                                                            <li key={index}>{instruction}</li>
                                                        ))}
                                                    </ol>
                                                ) : (
                                                    <p>None</p>
                                                )}
                                            </div>
                                            <div className="recipe-tags">
                                                {recipe.tags ? recipe.tags.map(tag => (
                                                    <span key={tag} className="tag">{tag}</span>
                                                )) : <span className="tag">No tags</span>}
                                            </div>
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </div>
                    )}
                </main>

                <aside className="side-column">
                    <section className="side-panel">
                        <h3>{authMode === "signin" ? "Sign In" : "Sign Up"}</h3>
                        <form onSubmit={authMode === "signin" ? handleSignIn : handleSignUp}>
                            <input
                                className="search-input"
                                type="text"
                                placeholder="Username"
                                value={authForm.username}
                                onChange={(e) => handleAuthFieldChange("username", e.target.value)}
                            />
                            <input
                                className="search-input"
                                type="password"
                                placeholder="Password"
                                value={authForm.password}
                                onChange={(e) => handleAuthFieldChange("password", e.target.value)}
                            />
                            {authMode === "signup" && (
                                <input
                                    className="search-input"
                                    type="email"
                                    placeholder="Email"
                                    value={authForm.email}
                                    onChange={(e) => handleAuthFieldChange("email", e.target.value)}
                                />
                            )}
                            <button className="btn btn-primary" type="submit">
                                {authMode === "signin" ? "Sign In" : "Sign Up"}
                            </button>
                            <button
                                className="btn btn-secondary"
                                type="button"
                                onClick={() => setAuthMode(authMode === "signin" ? "signup" : "signin")}
                            >
                                Switch to {authMode === "signin" ? "Sign Up" : "Sign In"}
                            </button>
                            {accessToken && (
                                <button className="btn btn-secondary" type="button" onClick={handleSignOut}>Sign Out</button>
                            )}
                        </form>
                        {authMessage && <p style={{ color: "green" }}>{authMessage}</p>}
                        {authError && <p className="error-message">{authError}</p>}
                    </section>

                    <section className="side-panel">
                        <h3>Create Recipe</h3>
                        {!accessToken ? (
                            <p>Please sign in to create a recipe.</p>
                        ) : (
                            <form onSubmit={handleCreateRecipe}>
                                <input className="search-input" placeholder="Name" value={createForm.name} onChange={(e) => handleCreateFieldChange("name", e.target.value)} />
                                <input className="search-input" placeholder="Tags (comma separated)" value={createForm.tags} onChange={(e) => handleCreateFieldChange("tags", e.target.value)} />
                                <input className="search-input" placeholder="Ingredients (comma separated)" value={createForm.ingredients} onChange={(e) => handleCreateFieldChange("ingredients", e.target.value)} />
                                <input className="search-input" placeholder="Instructions (comma separated)" value={createForm.instructions} onChange={(e) => handleCreateFieldChange("instructions", e.target.value)} />
                                <input className="search-input" placeholder="Image URL (e.g. static/images/pasta.jpg)" value={createForm.imageUrl} onChange={(e) => handleCreateFieldChange("imageUrl", e.target.value)} />
                                <button className="btn btn-primary" type="submit">Create Recipe</button>
                            </form>
                        )}
                        {createMessage && <p style={{ color: "green" }}>{createMessage}</p>}
                        {createError && <p className="error-message">{createError}</p>}
                    </section>
                </aside>
            </div>
        </div>
    );
}
export default App;