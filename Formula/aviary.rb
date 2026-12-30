# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.361'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.361/aviary_v1.0.361_darwin_arm64.tar.gz'
      sha256 'ac42b83d08199d50ec67f99254bdd17620a0a9bea2e1e9c5fb755e126c6f1412'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.361/aviary_v1.0.361_darwin_amd64.tar.gz'
      sha256 '8e28ae36b3a2ecaa90fcc8a26818d0c3a81025006a6f1286b30053c914130700'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.361/aviary_v1.0.361_linux_arm64.tar.gz'
      sha256 'fa8e87c97ab3233becffd080c8d56af3343a11ab018c8cbb4e8df1ccb1875815'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.361/aviary_v1.0.361_linux_amd64.tar.gz'
      sha256 '4e9ceac10989c5e5366498bc8e5c9a700a05a2299e6069fab49f023d2fcff770'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
