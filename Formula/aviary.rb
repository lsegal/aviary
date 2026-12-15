# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.195'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.195/aviary_v1.0.195_darwin_arm64.tar.gz'
      sha256 '40e4404bb5c288982c224b9cf741908dae750c62fa2e68ae8b95976d68669fdf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.195/aviary_v1.0.195_darwin_amd64.tar.gz'
      sha256 '495dfee182a734c33d3b70de439bae33965a6caba5ae5f8eea2058af6cfe090c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.195/aviary_v1.0.195_linux_arm64.tar.gz'
      sha256 '97c5979ea8e2cb9656bac1915afa0bbf944a614cef7805e95c14544ecbdf07b6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.195/aviary_v1.0.195_linux_amd64.tar.gz'
      sha256 'e6c5ebc06d117bc7f643a139749cebf6e08d5fb46e2d7db3de1cef2fa0f29bb5'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
