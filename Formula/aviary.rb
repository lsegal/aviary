# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.107'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.107/aviary_v1.0.107_darwin_arm64.tar.gz'
      sha256 '31999dff35d73ce87f97824aea3569bfa6947a7ca1ed45dc4de0862238e3e393'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.107/aviary_v1.0.107_darwin_amd64.tar.gz'
      sha256 '817dd744bcb6f6aeac52b9f62ad7c1d5db37b8974f4018a08e52ba70189fb122'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.107/aviary_v1.0.107_linux_arm64.tar.gz'
      sha256 '90df104ad09029b6bf19e11b2e4b6789746b1d54c108c4168240eb8d675d8d96'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.107/aviary_v1.0.107_linux_amd64.tar.gz'
      sha256 'e2d5d1448ed1038d594cf7433609485fb4add996ebe9a35857435b38dcac96d3'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
