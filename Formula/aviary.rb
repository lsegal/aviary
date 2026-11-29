# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.29'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.29/aviary_v1.0.29_darwin_arm64.tar.gz'
      sha256 'e6b4b14a7d227147f49e5a5e8042f5c32fa2c2d77954c44f7c456aa59beaa3b5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.29/aviary_v1.0.29_darwin_amd64.tar.gz'
      sha256 '2fc6d167a62e1e4325c93696c7c0693e0c45752689ea3748a56a91edcd533524'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.29/aviary_v1.0.29_linux_arm64.tar.gz'
      sha256 'c79567fc32d15c26060cb74ed51a7ba06bfabb4387cde3c9f6c3564ef9cad672'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.29/aviary_v1.0.29_linux_amd64.tar.gz'
      sha256 '59c81105255321a6175ff004dc4f3a0265824bd1fe3f535bf127e301891cf095'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
