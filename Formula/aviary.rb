# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.86'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.86/aviary_v1.0.86_darwin_arm64.tar.gz'
      sha256 '6673c68361be07ca4cbefeb1bc91e6c1a808f86750c8e6eef58e86ee009bed31'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.86/aviary_v1.0.86_darwin_amd64.tar.gz'
      sha256 'b307f754beec774bfcf8496fa98599bf909a6d648a9e21ea40e6f8555e0b34e5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.86/aviary_v1.0.86_linux_arm64.tar.gz'
      sha256 '47a2e8933d9617631b58c1d1308d1fa8f9555585a2e8ead4c099571113cc701c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.86/aviary_v1.0.86_linux_amd64.tar.gz'
      sha256 '30948750c1350c2c34338a8496c147e3c4ae332da4fe0648f349ff59fa5cd4de'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
