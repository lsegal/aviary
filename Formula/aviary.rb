# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.251'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.251/aviary_v1.0.251_darwin_arm64.tar.gz'
      sha256 'cc4ec6e572649a114d2ad3dd0bcbd6773d820ccb4eb26a57686a5c5a093293b7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.251/aviary_v1.0.251_darwin_amd64.tar.gz'
      sha256 '99f4304d466f39b42dab5041bda31587afc42d7fb85fb122691529f0e0d110dc'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.251/aviary_v1.0.251_linux_arm64.tar.gz'
      sha256 'a8c559160e1bd1a7a6b153aba77f5ebb541e98dc435e8353375459c8648dc8ea'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.251/aviary_v1.0.251_linux_amd64.tar.gz'
      sha256 'b482c768f76765dbe1ac4deddd27d12f69efa9ee928229070b6dc73cd56dd1b2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
