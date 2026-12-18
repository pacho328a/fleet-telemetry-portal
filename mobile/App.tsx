import Constants from "expo-constants";
import { StatusBar } from "expo-status-bar";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { loadSetting, saveSetting } from "./src/db";
import { useTracker } from "./src/useTracker";

// In development the backend runs on the same computer that serves the app.
const devHost = Constants.expoConfig?.hostUri?.split(":")[0] ?? "localhost";

function useSetting(key: string, fallback: string) {
  const [value, setValue] = useState(() => loadSetting(key, fallback));
  return [value, (next: string) => (saveSetting(key, next), setValue(next))] as const;
}

export default function App() {
  const [serverUrl, setServerUrl] = useSetting("serverUrl", `http://${devHost}:8090`);
  const [apiKey, setApiKey] = useSetting("apiKey", "dev-local-key");
  const [vehicleId, setVehicleId] = useSetting("vehicleId", "CONDUCTOR-1");
  const { tracking, setTracking, queued, sent, online, message } = useTracker({ serverUrl, apiKey, vehicleId });
  const validId = /^[A-Za-z0-9_-]{1,64}$/.test(vehicleId);

  return (
    <ScrollView contentContainerStyle={styles.screen} keyboardShouldPersistTaps="handled">
      <StatusBar style="dark" />
      <Text style={styles.title}>App del conductor</Text>
      <Text style={[styles.badge, { color: online ? "#16804b" : "#c53030" }]}>{online ? "Conectado" : "Sin conexión: guardando en el teléfono"}</Text>

      <View style={styles.counters}>
        <Counter label="Pendientes" value={queued} />
        <Counter label="Enviados" value={sent} />
      </View>
      {message ? <Text style={styles.message}>{message}</Text> : null}

      <Pressable
        accessibilityRole="button"
        disabled={!validId}
        onPress={() => setTracking(!tracking)}
        style={[styles.button, tracking && styles.stop, !validId && styles.disabled]}
      >
        <Text style={styles.buttonText}>{tracking ? "Detener recorrido" : "Iniciar recorrido"}</Text>
      </Pressable>

      <Field label="Vehículo (letras, números, - y _)" value={vehicleId} onChange={setVehicleId} editable={!tracking} />
      <Field label="Servidor" value={serverUrl} onChange={setServerUrl} />
      <Field label="Clave de API" value={apiKey} onChange={setApiKey} secret />
    </ScrollView>
  );
}

function Counter({ label, value }: { label: string; value: number }) {
  return (
    <View style={styles.counter}>
      <Text style={styles.number}>{value}</Text>
      <Text style={styles.label}>{label}</Text>
    </View>
  );
}

function Field(props: { label: string; value: string; onChange: (v: string) => void; editable?: boolean; secret?: boolean }) {
  return (
    <View>
      <Text style={styles.label}>{props.label}</Text>
      <TextInput
        style={styles.input}
        value={props.value}
        onChangeText={props.onChange}
        editable={props.editable}
        secureTextEntry={props.secret}
        autoCapitalize="none"
        autoCorrect={false}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { padding: 24, paddingTop: 72, gap: 16 },
  title: { fontSize: 26, fontWeight: "700", color: "#17202e" },
  badge: { fontSize: 15, fontWeight: "600" },
  counters: { flexDirection: "row", gap: 12 },
  counter: { flex: 1, backgroundColor: "#f4f5f7", borderRadius: 10, padding: 16 },
  number: { fontSize: 34, fontWeight: "700", fontVariant: ["tabular-nums"] },
  label: { color: "#687386", marginBottom: 4 },
  message: { color: "#b7791f" },
  button: { backgroundColor: "#174ea6", borderRadius: 10, padding: 18, alignItems: "center" },
  stop: { backgroundColor: "#c53030" },
  disabled: { opacity: 0.4 },
  buttonText: { color: "#fff", fontSize: 17, fontWeight: "600" },
  input: { borderWidth: 1, borderColor: "#dfe3ea", borderRadius: 8, padding: 12, fontSize: 16 },
});
