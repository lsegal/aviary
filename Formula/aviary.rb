# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.178'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.178/aviary_v1.0.178_darwin_arm64.tar.gz'
      sha256 '043b9782ba9a9f50cd5772b19c07d7796249bce377b750b601666f06f4880b30'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.178/aviary_v1.0.178_darwin_amd64.tar.gz'
      sha256 '60ecb693d508b14a4a5f009cccf6becf86a9e063d27c778b937f91aa4a430a9e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.178/aviary_v1.0.178_linux_arm64.tar.gz'
      sha256 '9b9e077cf6752f9b0093c1fc790fb87402fb282270ca440080a97a8b0aea5fd6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.178/aviary_v1.0.178_linux_amd64.tar.gz'
      sha256 '5e5a5a5c189d5897b8fb5b3875e3c30a91c1de8b30850783f918c62dea33f215'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
