# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.36'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.36/aviary_v1.0.36_darwin_arm64.tar.gz'
      sha256 '87f9fb2bef77e1c2a8900ff101361d3fc3459d6737846f454a28582c9e74352a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.36/aviary_v1.0.36_darwin_amd64.tar.gz'
      sha256 'a35820920fd0a21b8046885729fbdc7fffe26a116c0c048d43ae25fda2c70226'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.36/aviary_v1.0.36_linux_arm64.tar.gz'
      sha256 '5278f4bbda1c5f1729095fcb6607d9b127f80b61b45cd657a13b3afdcb3f6321'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.36/aviary_v1.0.36_linux_amd64.tar.gz'
      sha256 'f268a403a9bec2dc0b202b6e01b0d33bb4677ef1533c62fe24dc674f9ed6c2e7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
