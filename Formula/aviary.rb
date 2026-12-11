# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.153'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.153/aviary_v1.0.153_darwin_arm64.tar.gz'
      sha256 '60f34c5220950e67832ecf7a2b62d2e6809aeebef52c8be96fd5684086cf4bec'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.153/aviary_v1.0.153_darwin_amd64.tar.gz'
      sha256 '95d5ed0f3ef2c8818b0b31f82bdee0adfc750ab80dcd6a23f00b2767a670caf5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.153/aviary_v1.0.153_linux_arm64.tar.gz'
      sha256 'ff17e92ef9af98e4f2f7c29eb341e595ce76d3a56db14c9ee3885b758a32eb96'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.153/aviary_v1.0.153_linux_amd64.tar.gz'
      sha256 '8177e2529c6096569c495b48525ec4db719857a85154501130681962811762d1'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
