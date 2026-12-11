# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.156'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.156/aviary_v1.0.156_darwin_arm64.tar.gz'
      sha256 '450d636025cf6f02440117448020333f145423a67d40b7c810a4c397f7031b5f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.156/aviary_v1.0.156_darwin_amd64.tar.gz'
      sha256 '4d2025ee1d7cc507745e5869b82ae65d51ca77e3cb023b89525284e3c49a9fdb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.156/aviary_v1.0.156_linux_arm64.tar.gz'
      sha256 '4e333142ae1c37a7b0b1c62a1804a5ae481de7b730ac1c6f1b48707dce3da0af'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.156/aviary_v1.0.156_linux_amd64.tar.gz'
      sha256 '9c432db3c2499e9cc5c89aebf3f859e1a68c6ffeadb0e8aa90078628d487b9d7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
